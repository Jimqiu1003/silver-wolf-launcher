#![forbid(unsafe_code)]

use std::{env, num::NonZeroU16, process::ExitCode, time::Duration};

fn run() -> Result<(), String> {
    let args: Vec<_> = env::args().skip(1).collect();
    let [command, port, timeout_ms] = args.as_slice() else {
        return Err("usage: silverwolf-network probe-dispatch PORT TIMEOUT_MS".into());
    };
    if command != "probe-dispatch" {
        return Err("unknown network command".into());
    }
    let port = port.parse::<NonZeroU16>().map_err(|_| "invalid port")?;
    let timeout = timeout_ms
        .parse::<u64>()
        .ok()
        .filter(|value| (1..=300_000).contains(value))
        .ok_or("timeout must be between 1 and 300000 milliseconds")?;
    silverwolf_network::wait_dispatch(port, Duration::from_millis(timeout))
}

fn main() -> ExitCode {
    match run() {
        Ok(()) => ExitCode::SUCCESS,
        Err(error) => {
            eprintln!("{error}");
            ExitCode::FAILURE
        }
    }
}
