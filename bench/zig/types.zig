// The same work as bench/language/types.neo.
const std = @import("std");
const par = @import("par.zig");

const Shape = union(enum) { dot, circle: f64, rect: [2]f64, tri: [3]f64 };
fn area(s: Shape) f64 {
    return switch (s) {
        .dot => 0.0,
        .circle => |r| r * r * 3.0,
        .rect => |v| v[0] * v[1],
        .tri => |v| v[0] + v[1] * 2.0 + v[2] * 4.0,
    };
}
fn shape(i: usize) Shape {
    const x: f64 = @floatFromInt(i % 10);
    return switch (i % 4) {
        0 => .dot,
        1 => .{ .circle = x },
        2 => .{ .rect = .{ x, 2.0 } },
        else => .{ .tri = .{ x, 1.0, 0.5 } },
    };
}
const Disc = struct {
    radius: f64,
    fn size(d: Disc) f64 {
        return d.radius * d.radius * 3.0;
    }
};
const Box = struct {
    width: f64,
    height: f64,
    fn size(b: Box) f64 {
        return b.width * b.height;
    }
};
fn total(comptime T: type, items: []const T) f64 {
    var all: f64 = 0.0;
    for (items) |x| all += x.size();
    return all;
}
pub fn main(init: std.process.Init) !void {
    const args = try par.intArgs(init, 3, "types mode n rounds");
    const n: usize = @intCast(args[1]);
    var all: f64 = 0.0;
    if (args[0] == 0) {
        const shapes = try init.gpa.alloc(Shape, n);
        defer init.gpa.free(shapes);
        for (shapes, 0..) |*s, i| s.* = shape(i);
        var r: i64 = 0;
        while (r < args[2]) : (r += 1) {
            var part: f64 = 0.0;
            for (shapes) |s| part += area(s);
            all += part;
        }
    } else {
        const discs = try init.gpa.alloc(Disc, n);
        defer init.gpa.free(discs);
        const boxes = try init.gpa.alloc(Box, n);
        defer init.gpa.free(boxes);
        for (discs, boxes, 0..) |*d, *b, i| {
            d.* = .{ .radius = @floatFromInt(i % 10) };
            b.* = .{ .width = @floatFromInt(i % 7), .height = 2.0 };
        }
        var r: i64 = 0;
        while (r < args[2]) : (r += 1) all = all + total(Disc, discs) + total(Box, boxes);
    }
    try par.printLine(init.io, "{d}", .{@as(i64, @intFromFloat(all))});
}
