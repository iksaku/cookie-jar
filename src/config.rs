use laravel::config::Section;

#[derive(Clone, Section)]
pub struct Deployment {
    #[env("TRUSTED_PROXIES")]
    pub trusted_proxies: Option<String>,
}
