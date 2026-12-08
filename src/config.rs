use laravel::config::Section;

#[derive(Clone, Section)]
pub struct Deployment {
    #[env("TRUSTED_PROXIES")]
    pub trusted_proxies: Option<String>,
}

#[derive(Clone, Section)]
pub struct Sockudo {
    #[env("SOCKUDO_BINARY", default = "/usr/local/bin/sockudo")]
    pub binary: String,
    #[env("SOCKUDO_ALLOW_MEMORY_DRIVERS", default = false)]
    pub allow_memory_drivers: bool,
    #[env("SOCKUDO_LISTEN_HOST", default = "127.0.0.1")]
    pub listen_host: String,
    #[env("SOCKUDO_LISTEN_PORT", default = 8080)]
    pub listen_port: u16,
    #[env("SOCKUDO_PUBLIC_HOST", default = "localhost")]
    pub public_host: String,
    #[env("SOCKUDO_PUBLIC_PORT", default = 8080)]
    pub public_port: u16,
    #[env("SOCKUDO_PUBLIC_TLS", default = false)]
    pub public_tls: bool,
}
