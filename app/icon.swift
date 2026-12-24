// Draws the app icon at 1024 px into the file named by the first argument.
import Cocoa

let side = 1024
let bitmap = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: side, pixelsHigh: side, bitsPerSample: 8, samplesPerPixel: 4,
                              hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0)!
NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: bitmap)
func colour(_ hex: Int, _ alpha: CGFloat = 1) -> NSColor {
    NSColor(deviceRed: CGFloat(hex >> 16) / 255, green: CGFloat(hex >> 8 & 255) / 255, blue: CGFloat(hex & 255) / 255, alpha: alpha)
}
let tile = NSBezierPath(roundedRect: NSRect(x: 100, y: 100, width: 824, height: 824), xRadius: 185, yRadius: 185)
NSGradient(starting: colour(0x178A68), ending: colour(0x0F6D54))!.draw(in: tile, angle: -90)
let pulse = NSBezierPath()
for (step, point) in [(10, 22), (15, 22), (19, 12), (25, 32), (29, 22), (34, 22)].enumerated() {
    let at = NSPoint(x: 100 + 824 * CGFloat(point.0) / 44, y: 924 - 824 * CGFloat(point.1) / 44)
    if step == 0 { pulse.move(to: at) } else { pulse.line(to: at) }
}
pulse.lineWidth = 50
pulse.lineCapStyle = .round
pulse.lineJoinStyle = .round
colour(0xFFFFFF).setStroke()
pulse.stroke()
try! bitmap.representation(using: .png, properties: [:])!.write(to: URL(fileURLWithPath: CommandLine.arguments[1]))
