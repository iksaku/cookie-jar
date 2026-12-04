use std::sync::{OnceLock, mpsc};
use std::time::Duration;

use inertia::ssr::{Gateway, Rendered};
use serde_json::Value;
use tokio::sync::oneshot;

const BUNDLE: &str = include_str!("../bootstrap/ssr/renderer.js");
const TIMEOUT: Duration = Duration::from_secs(2);
type Job = (Value, oneshot::Sender<Result<Rendered, String>>);

pub struct EmbeddedGateway {
    pub enabled: bool,
}

impl Gateway for EmbeddedGateway {
    async fn dispatch(&self, page: &inertia::Page, _: &inertia::Request) -> Option<Rendered> {
        if !self.enabled {
            return None;
        }
        static WORKER: OnceLock<mpsc::SyncSender<Job>> = OnceLock::new();
        let worker = WORKER.get_or_init(|| {
            let platform = v8::new_default_platform(0, false).make_shared();
            v8::V8::initialize_platform(platform);
            v8::V8::initialize();
            let (sender, receiver) = mpsc::sync_channel::<Job>(8);
            std::thread::Builder::new()
                .name("inertia-v8".into())
                .spawn(move || {
                    for (page, reply) in receiver {
                        if !reply.is_closed() {
                            let _ = reply.send(render(&page));
                        }
                    }
                })
                .expect("the V8 render worker should start");
            sender
        });
        let (reply, result) = oneshot::channel();
        // Bound both queue size and total request wait, without blocking Tokio.
        if worker
            .try_send((serde_json::to_value(page).ok()?, reply))
            .is_err()
        {
            eprintln!("Inertia V8 SSR queue unavailable; rendering on the client");
            return None;
        }
        match tokio::time::timeout(TIMEOUT, result).await {
            Ok(Ok(Ok(rendered))) => Some(rendered),
            Ok(Ok(Err(error))) => {
                eprintln!("Inertia V8 SSR failed: {error}; rendering on the client");
                None
            }
            _ => {
                eprintln!("Inertia V8 SSR failed or timed out; rendering on the client");
                None
            }
        }
    }
}

fn evaluate<'s>(
    scope: &mut v8::PinScope<'s, '_>,
    code: &str,
) -> Result<v8::Local<'s, v8::Value>, String> {
    v8::tc_scope!(let scope, scope);
    let source = v8::String::new(scope, code).ok_or("source allocation failed")?;
    let result = v8::Script::compile(scope, source, None).and_then(|script| script.run(scope));
    result.ok_or_else(|| {
        scope
            .exception()
            .map(|error| error.to_rust_string_lossy(scope))
            .unwrap_or_else(|| "V8 execution terminated".into())
    })
}

fn render(page: &Value) -> Result<Rendered, String> {
    // Vue/Inertia module singletons must not carry private props between requests.
    let isolate = &mut v8::Isolate::new(v8::CreateParams::default());
    let handle = isolate.thread_safe_handle();
    let (finished, timeout) = mpsc::channel();
    let watchdog = std::thread::spawn(move || {
        if timeout.recv_timeout(TIMEOUT).is_err() {
            handle.terminate_execution();
        }
    });
    let result = (|| {
        v8::scope!(let scope, isolate);
        let context = v8::Context::new(scope, Default::default());
        let scope = &mut v8::ContextScope::new(scope, context);
        evaluate(scope, BUNDLE)?;
        let call = format!("renderPage({}).then(JSON.stringify)", page);
        let value = evaluate(scope, &call)?;
        let promise = v8::Local::<v8::Promise>::try_from(value)
            .map_err(|_| "renderer must return a Promise")?;
        scope.perform_microtask_checkpoint();
        if scope.is_execution_terminating() {
            return Err("V8 render exceeded two seconds".into());
        }
        match promise.state() {
            v8::PromiseState::Fulfilled => {
                #[derive(serde::Deserialize)]
                struct Output {
                    head: Vec<String>,
                    body: String,
                }
                let output: Output =
                    serde_json::from_str(&promise.result(scope).to_rust_string_lossy(scope))
                        .map_err(|error| error.to_string())?;
                Ok(Rendered {
                    head: output.head,
                    body: output.body,
                })
            }
            v8::PromiseState::Rejected => Err(promise.result(scope).to_rust_string_lossy(scope)),
            v8::PromiseState::Pending => {
                Err("pending Promise: SSR has no host I/O event loop".into())
            }
        }
    })();
    let _ = finished.send(());
    let _ = watchdog.join();
    result
}
