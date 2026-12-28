#![forbid(unsafe_code)]
//! Local Dispatch readiness. DNS, system proxies and redirects are excluded.

use reqwest::{StatusCode, blocking::Client, redirect::Policy};
use std::{
    io::Read,
    num::NonZeroU16,
    thread,
    time::{Duration, Instant},
};

/// Wait for an HTTP 200 with at least one response byte. This checks the
/// service only. It does not establish where a game client is connected.
pub fn wait_dispatch(port: NonZeroU16, timeout: Duration) -> Result<(), String> {
    let client = Client::builder()
        .no_proxy()
        .redirect(Policy::none())
        .build()
        .map_err(|err| format!("cannot initialize Dispatch probe: {err}"))?;
    let url = format!("http://127.0.0.1:{port}/query_dispatch");
    let started = Instant::now();
    loop {
        let remaining = timeout.saturating_sub(started.elapsed());
        if remaining.is_zero() {
            return Err(format!(
                "local Dispatch on port {port} did not become ready"
            ));
        }
        let ready = client
            .get(&url)
            .timeout(remaining.min(Duration::from_secs(4)))
            .send()
            .is_ok_and(|mut response| {
                response.status() == StatusCode::OK && response.read_exact(&mut [0]).is_ok()
            });
        if ready {
            return Ok(());
        }
        thread::sleep(Duration::from_millis(250).min(timeout.saturating_sub(started.elapsed())));
    }
}
