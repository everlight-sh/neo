// The same measurements as library.neo with Rust's standard library. Rust has
// no logger, time zones or tasks in std: the log lines are written by hand
// with write!, tasks are threads, and the timezone line is left out.
use std::fmt::Write;
use std::process::{Command, Stdio};
use std::time::Instant;

fn report(name: &str, result: i64, start: Instant) {
    println!("{} {} {:.1}", name, result, start.elapsed().as_nanos() as f64 / 1e6);
}

fn stamp(out: &mut String, ms: i64) {
    let days = ms.div_euclid(86_400_000);
    let clock = ms.rem_euclid(86_400_000);
    let z = days + 719_468;
    let era = z.div_euclid(146_097);
    let doe = z.rem_euclid(146_097);
    let yoe = (doe - doe / 1460 + doe / 36_524 - doe / 146_096) / 365;
    let doy = doe - (365 * yoe + yoe / 4 - yoe / 100);
    let mp = (5 * doy + 2) / 153;
    let d = doy - (153 * mp + 2) / 5 + 1;
    let m = if mp < 10 { mp + 3 } else { mp - 9 };
    let y = yoe + era * 400 + if m <= 2 { 1 } else { 0 };
    write!(out, "{:04}-{:02}-{:02}T{:02}:{:02}:{:02}.{:03}Z", y, m, d, clock / 3_600_000, clock / 60_000 % 60, clock / 1000 % 60, clock % 1000).unwrap();
}

fn log_lines(json: bool, count: i64) -> i64 {
    let mut total = 0i64;
    for i in 0..count {
        let mut line = String::new();
        if json {
            line.push_str("{\"time\":\"");
            stamp(&mut line, 1_765_200_000_000 + i * 37);
            write!(line, "\",\"level\":\"INFO\",\"msg\":{:?},\"user\":{:?},\"request\":{},\"cached\":{},\"path\":{:?}}}\n", "request served", "anna", i, i % 2 == 0, "/api/items/list all").unwrap();
        } else {
            stamp(&mut line, 1_765_200_000_000 + i * 37);
            write!(line, " INFO request served user={} request={} cached={} path={:?}\n", "anna", i, i % 2 == 0, "/api/items/list all").unwrap();
        }
        total += std::hint::black_box(&line).len() as i64;
    }
    total
}

fn main() {
    let a = Instant::now();
    report("log-json", log_lines(true, 300000), a);
    let b = Instant::now();
    report("log-text", log_lines(false, 300000), b);

    let d = Instant::now();
    let mut x: u64 = 12345;
    for i in 0..50_000_000u64 {
        x = (x * x + i + 7) % 4294967291;
    }
    report("u64", x as i64, d);

    let e = Instant::now();
    let name = "orders";
    let mut total = 0i64;
    for i in 0..1_000_000i64 {
        let s = format!("user {} scored {} in {}: {}", i, i * 7 % 1000, name, i % 3 == 0);
        total += std::hint::black_box(&s).len() as i64;
    }
    report("format", total, e);

    let f = Instant::now();
    let mut ok = 0i64;
    for _ in 0..1000 {
        if Command::new("/bin/true").stdin(Stdio::inherit()).status().map(|s| s.success()).unwrap_or(false) {
            ok += 1;
        }
    }
    report("spawn", ok, f);

    let g = Instant::now();
    let mut done = 0i64;
    for _ in 0..100 {
        let handles: Vec<_> = (0..2000).map(|_| std::thread::spawn(|| { std::thread::yield_now(); "x".len() })).collect();
        for h in handles {
            done += h.join().unwrap() as i64;
        }
    }
    report("tasks", done, g);
}
