use silverwolf_network::wait_dispatch;
use std::{
    io::{BufRead, BufReader, Write},
    net::TcpListener,
    num::NonZeroU16,
    thread,
    time::Duration,
};

fn local_server(responses: Vec<String>) -> (NonZeroU16, thread::JoinHandle<()>) {
    let listener = TcpListener::bind("127.0.0.1:0").unwrap();
    let port = NonZeroU16::new(listener.local_addr().unwrap().port()).unwrap();
    let deadline = std::time::Instant::now() + Duration::from_secs(3);
    listener.set_nonblocking(true).unwrap();
    let service = thread::spawn(move || {
        for response in responses {
            let mut connection = loop {
                match listener.accept() {
                    Ok((connection, _)) => break connection,
                    Err(err)
                        if err.kind() == std::io::ErrorKind::WouldBlock
                            && std::time::Instant::now() < deadline =>
                    {
                        thread::sleep(Duration::from_millis(5));
                    }
                    Err(err) => panic!("accept failed: {err}"),
                }
            };
            connection
                .set_read_timeout(Some(Duration::from_secs(1)))
                .unwrap();
            let mut reader = BufReader::new(&connection);
            let mut line = String::new();
            reader.read_line(&mut line).unwrap();
            assert_eq!(line, "GET /query_dispatch HTTP/1.1\r\n");
            loop {
                line.clear();
                if reader.read_line(&mut line).unwrap() == 0 || line == "\r\n" {
                    break;
                }
            }
            connection.write_all(response.as_bytes()).unwrap();
        }
    });
    (port, service)
}

#[test]
fn waits_for_an_application_response() {
    let (port, worker) = local_server(vec![
        "HTTP/1.1 404 Not Found\r\nConnection: close\r\nContent-Length: 0\r\n\r\n".into(),
        "HTTP/1.1 200 OK\r\nConnection: close\r\nContent-Length: 0\r\n\r\n".into(),
        "HTTP/1.1 200 OK\r\nConnection: close\r\nTransfer-Encoding: chunked\r\n\r\n1\r\nx\r\n0\r\n\r\n".into(),
    ]);
    assert!(wait_dispatch(port, Duration::from_secs(3)).is_ok());
    worker.join().unwrap();
}

#[test]
fn rejects_a_redirect_without_contacting_the_location() {
    let target = TcpListener::bind("127.0.0.1:0").unwrap();
    target.set_nonblocking(true).unwrap();
    let (port, worker) = local_server(vec![format!(
        "HTTP/1.1 302 Found\r\nLocation: http://{}/\r\nConnection: close\r\nContent-Length: 0\r\n\r\n",
        target.local_addr().unwrap()
    )]);
    assert!(wait_dispatch(port, Duration::from_millis(500)).is_err());
    worker.join().unwrap();
    assert_eq!(
        target.accept().unwrap_err().kind(),
        std::io::ErrorKind::WouldBlock
    );
}
