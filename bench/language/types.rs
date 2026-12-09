// The same work as types.neo.
use std::env;
enum Shape { Dot, Circle(f64), Rect(f64, f64), Tri(f64, f64, f64) }
fn area(s: &Shape) -> f64 {
    match s { Shape::Dot => 0.0, Shape::Circle(r) => r * r * 3.0, Shape::Rect(w, h) => w * h, Shape::Tri(a, b, c) => a + b * 2.0 + c * 4.0 }
}
fn shape(i: i64) -> Shape {
    let x = (i % 10) as f64;
    match i % 4 { 0 => Shape::Dot, 1 => Shape::Circle(x), 2 => Shape::Rect(x, 2.0), _ => Shape::Tri(x, 1.0, 0.5) }
}
trait Measured { fn size(&self) -> f64; }
struct Disc { radius: f64 }
struct Bx { width: f64, height: f64 }
impl Measured for Disc { fn size(&self) -> f64 { self.radius * self.radius * 3.0 } }
impl Measured for Bx { fn size(&self) -> f64 { self.width * self.height } }
fn total<T: Measured>(items: &[T]) -> f64 { let mut all = 0.0; for x in items { all += x.size(); } all }
fn main() {
    let a: Vec<i64> = env::args().skip(1).map(|x| x.parse().unwrap()).collect();
    let (mode, n, rounds) = (a[0], a[1], a[2]);
    let mut all = 0.0;
    if mode == 0 {
        let shapes: Vec<Shape> = (0..n).map(shape).collect();
        for _ in 0..rounds { let mut part = 0.0; for s in &shapes { part += area(s); } all += part; }
    } else {
        let discs: Vec<Disc> = (0..n).map(|i| Disc { radius: (i % 10) as f64 }).collect();
        let boxes: Vec<Bx> = (0..n).map(|i| Bx { width: (i % 7) as f64, height: 2.0 }).collect();
        for _ in 0..rounds { all = all + total(&discs) + total(&boxes); }
    }
    println!("{}", all as i64);
}
