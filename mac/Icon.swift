import AppKit
let output = URL(fileURLWithPath:CommandLine.arguments[1])
for size in [16,32,128,256,512] {
    for scale in [1,2] {
        let n = size*scale
        let bitmap = NSBitmapImageRep(bitmapDataPlanes:nil, pixelsWide:n, pixelsHigh:n,bitsPerSample:8,samplesPerPixel:4,hasAlpha:true,isPlanar:false,colorSpaceName:.deviceRGB,bytesPerRow:0,bitsPerPixel:0)!
        NSGraphicsContext.saveGraphicsState()
        NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep:bitmap)
        let g = NSGraphicsContext.current!.cgContext
        g.scaleBy(x:CGFloat(n)/1024, y:CGFloat(n)/1024)
        let shape = NSBezierPath(roundedRect:NSRect(x:90,y:90,width:844,height:844),xRadius:198,yRadius:198)
        NSGradient(starting:NSColor(srgbRed:0.36,green:0.56,blue:1,alpha:1),
                   ending:NSColor(srgbRed:0.11,green:0.22,blue:0.78,alpha:1))!.draw(in:shape,angle:-70)
        for (index,h) in [335,483,242].enumerated() {
            NSColor.white.setFill()
            NSBezierPath(roundedRect:NSRect(x:275+182*index,y:752-h,width:110,height:h),xRadius:55,yRadius:55).fill()
        }
        NSGraphicsContext.restoreGraphicsState()
        let file = "icon_\(size)x\(size)" + (scale == 1 ? "" : "@2x") + ".png"
        try bitmap.representation(using:.png,properties:[:])!.write(to:output.appendingPathComponent(file))
    }
}
