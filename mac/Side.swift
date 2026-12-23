import AppKit
import SwiftUI

struct Row: Decodable, Identifiable {
    let threadID, Source, Title, Stage, Time, Link: String
    enum CodingKeys: String, CodingKey { case threadID = "ID", Source, Title, Stage, Time, Link }
    var id: String { Source + ":" + threadID + Link }
    var style: (String, Color) {
        switch Stage {
        case "running": return ("执行中", .accentBlue)
        case "stopped": return ("中断", Color(red:0.80, green:0.20, blue:0.16))
        case "replied": return ("已回复", Color(red:0.02, green:0.50, blue:0.36))
        default: return ("最近", .dim)
        }
    }
    var bundle: String? {
        switch URL(string:Link)?.scheme {
        case "codex": return "com.openai.codex"
        case "workbuddy": return "com.tencent.workbuddy.mac"
        case "workbuddy-ai": return "com.workbuddy.workbuddy-ai"
        default: return nil
        }
    }
}

struct Snapshot: Decodable {
    let Tasks: [Row]
    let Warning: String
    static func read() -> Snapshot {
        let failure = Snapshot(Tasks:[], Warning:"暂时读不到任务，稍后会自动重试。")
        guard let ptr = SideSnapshot() else { return failure }
        defer { free(ptr) }
        return (try? JSONDecoder().decode(Snapshot.self, from: Data(bytes:ptr, count:strlen(ptr)))) ?? failure
    }
}

final class Model: ObservableObject {
    @Published var snapshot: Snapshot?
    @Published var selected = "全部"
    @Published var notice = ""
    @Published var folded = false
    var toggle: (() -> Void)?
    private var updating = false
    var visible: [Row] {
        (snapshot?.Tasks ?? []).filter { selected == "全部" || selected == $0.Source }
    }
    func refresh() {
        guard !updating else { return }
        updating = true
        DispatchQueue.global(qos:.utility).async {
            let value = Snapshot.read()
            DispatchQueue.main.async {
                self.snapshot = value
                self.updating = false
            }
        }
    }
    func open(_ row: Row) {
        let hint = "无法打开对话，请在 " + row.Source + " 搜索标题。"
        guard let id = row.bundle, let link = URL(string:row.Link),
              let app = NSWorkspace.shared.urlForApplication(withBundleIdentifier:id) else {
            notice = hint
            return
        }
        notice = ""
        NSWorkspace.shared.open([link], withApplicationAt:app, configuration:.init()) { _, error in
            if error != nil { DispatchQueue.main.async { self.notice = hint } }
        }
    }
}

extension Color {
    static let accentBlue = Color(red:0.14,green:0.36,blue:0.83)
    static let ink = Color(red:0.09,green:0.14,blue:0.23)
    static let dim = Color(red:0.34,green:0.41,blue:0.50)
    static let tone = Color(red:0.94,green:0.96,blue:0.98)
}

struct TaskButton: View {
    let row: Row
    let open: () -> Void
    @State private var hover = false
    var body: some View {
        Button(action:open) {
            VStack(alignment:.leading,spacing:6) {
                HStack(spacing:6) {
                    Circle().fill(row.style.1).frame(width:7,height:7)
                    Text(row.style.0).foregroundStyle(row.style.1).fontWeight(.semibold)
                    Text(row.Source).foregroundStyle(Color.dim).padding(.leading,3)
                    Spacer()
                    if hover { Image(systemName:"arrow.up.right").foregroundStyle(Color.accentBlue) }
                    else { Text(row.Time).foregroundStyle(Color.dim) }
                }.font(.system(size:11.5))
                Text(verbatim:row.Title).font(.system(size:13.5,weight:.medium))
                    .foregroundStyle(hover ? Color.accentBlue : Color.ink)
                    .multilineTextAlignment(.leading).lineLimit(2).fixedSize(horizontal:false,vertical:true)
            }.padding(.horizontal,15).padding(.vertical,12)
                .background(hover ? Color.tone : Color.white).contentShape(Rectangle())
        }.buttonStyle(.plain).help("打开 " + row.Source + " 对话 · " + row.Title)
            .onHover { hover = $0 }
    }
}

struct Side: View {
    @ObservedObject var model: Model
    let filters = ["全部","Codex","WorkBuddy"]
    var running: Int { model.visible.filter{$0.Stage == "running"}.count }
    var body: some View {
        Group {
            if model.folded {
                Button {model.toggle?()} label: {
                    VStack(spacing:8) {
                        Image(systemName:"sidebar.right").font(.system(size:16))
                        Text("\(running)").font(.system(size:16,weight:.bold,design:.rounded))
                    }.foregroundStyle(Color.accentBlue).frame(maxWidth:.infinity,maxHeight:.infinity).contentShape(Rectangle())
                }.help("展开小Side · 当前筛选中有 \(running) 条正在执行")
            } else {
                VStack(spacing:0) {
                    HStack(spacing:7) {
                        Image(systemName:"sidebar.right").foregroundStyle(Color.accentBlue)
                        Text("小Side").font(.system(size:17,weight:.bold,design:.rounded))
                        Spacer()
                        Text("\(running) 执行中").font(.system(size:11,weight:.medium)).foregroundStyle(Color.dim)
                        Button { model.toggle?() } label: {
                            Image(systemName:"chevron.right.2").frame(width:22,height:24)
                        }.help("收起侧栏")
                        Button { NSApp.terminate(nil) } label: {
                            Image(systemName:"xmark").frame(width:20,height:24)
                        }.help("退出小Side")
                    }.padding(.horizontal,14).padding(.top,12).padding(.bottom,10)
                    HStack(spacing:0) {
                        ForEach(filters,id:\.self) { label in
                            let active = label == model.selected
                            Button {model.selected = label; model.notice = ""} label: {
                                Text(label).font(.system(size:12,weight:.semibold))
                                    .foregroundStyle(active ? Color.accentBlue : Color.dim)
                                    .frame(maxWidth:.infinity).frame(height:27)
                                    .background(active ? Color.white : Color.clear, in:RoundedRectangle(cornerRadius:7))
                                    .contentShape(Rectangle())
                            }
                        }
                    }.padding(3).background(Color.tone,in:RoundedRectangle(cornerRadius:9))
                        .padding(.horizontal,12).padding(.bottom,7)
                    if let warning = model.snapshot?.Warning, !warning.isEmpty { warningText(warning) }
                    if !model.notice.isEmpty {
                        Button {model.notice = ""} label: {warningText(model.notice)}.help("关闭提示")
                    }
                    if model.visible.isEmpty {
                        VStack(spacing:10) {
                            Spacer()
                            Image(systemName:"tray").font(.system(size:25))
                            Text(model.snapshot == nil ? "正在读取本机任务…" :
                                model.snapshot?.Warning.isEmpty == false ? "等待下次刷新" : "还没有可显示的任务")
                            if model.snapshot?.Warning.isEmpty == true {
                                Text(model.selected == "全部" ? "先在 Codex 或 WorkBuddy 中发起对话。" : "先在 " + model.selected + " 中发起对话。")
                                    .multilineTextAlignment(.center)
                            }
                            Spacer()
                        }.foregroundStyle(Color.dim).font(.system(size:12)).padding(14)
                    } else {
                        ScrollView {
                            LazyVStack(spacing:0) {
                                ForEach(model.visible) { item in
                                    TaskButton(row:item) {model.open(item)}
                                    Rectangle().fill(Color.tone).frame(height:1).padding(.horizontal,15)
                                }
                            }
                        }.id(model.selected)
                    }
                    HStack {
                        Image(systemName:"clock.arrow.circlepath")
                        Text("每 5 秒刷新")
                        Spacer()
                        Text("最近 \(model.visible.count) 条")
                    }.font(.system(size:11)).foregroundStyle(Color.dim).padding(.horizontal,15)
                        .frame(height:32).background(Color.tone)
                }
            }
        }.buttonStyle(.plain).foregroundStyle(Color.ink).frame(maxWidth:.infinity,maxHeight:.infinity)
            .background(Color.white).clipShape(RoundedRectangle(cornerRadius:14))
            .overlay(RoundedRectangle(cornerRadius:14).stroke(Color.black.opacity(0.1)))
            .environment(\.colorScheme,.light)
    }
    func warningText(_ message:String) -> some View {
        Text(message).font(.system(size:12)).fixedSize(horizontal:false,vertical:true)
            .foregroundStyle(Color(red:0.49,green:0.29,blue:0.03))
            .padding(9).frame(maxWidth:.infinity).background(Color.orange.opacity(0.11))
    }
}

final class Panel: NSPanel {
    override var canBecomeKey: Bool {false}
    override var canBecomeMain: Bool {false}
}
final class Host: NSHostingView<Side> {
    override func acceptsFirstMouse(for event:NSEvent?) -> Bool { true }
}

final class Delegate: NSObject, NSApplicationDelegate {
    let model = Model()
    var window: Panel!
    var status: NSStatusItem!
    func applicationDidFinishLaunching(_ notification:Notification) {
        let frame = NSScreen.main?.visibleFrame ?? NSRect(x:0,y:0,width:1024,height:740)
        let h = min(630,frame.height-32)
        window = Panel(contentRect:NSRect(x:frame.maxX-298,y:frame.midY-h/2,width:286,height:h),
                       styleMask:[.borderless,.nonactivatingPanel],backing:.buffered,defer:false)
        window.level = .floating
        window.hidesOnDeactivate = false
        window.isMovableByWindowBackground = true
        window.collectionBehavior = [.canJoinAllSpaces,.fullScreenAuxiliary]
        window.isOpaque = false
        window.backgroundColor = .clear
        window.hasShadow = true
        window.isReleasedWhenClosed = false
        let host = Host(rootView:Side(model:model))
        host.sizingOptions = []
        window.contentView = host
        model.toggle = { [weak self] in self?.fold() }
        status = NSStatusBar.system.statusItem(withLength:NSStatusItem.squareLength)
        status.button?.image = NSImage(systemSymbolName:"sidebar.right",accessibilityDescription:"小Side")
        status.button?.toolTip = "小Side"
        let menu = NSMenu()
        for (label,action) in [("显示或隐藏侧栏",#selector(toggle)),("收起或展开",#selector(fold)),("退出小Side",#selector(quit))] {
            let item = menu.addItem(withTitle:label,action:action,keyEquivalent:"")
            item.target = self
        }
        status.menu = menu
        window.orderFrontRegardless()
        model.refresh()
        Timer.scheduledTimer(withTimeInterval:5,repeats:true) { [weak self] _ in self?.model.refresh() }
    }
    @objc func toggle() {
        if window.isVisible { window.orderOut(nil) }
        else { window.orderFrontRegardless() }
    }
    @objc func fold() {
        let f = window.frame
        let screen = window.screen?.visibleFrame ?? NSScreen.main!.visibleFrame
        model.folded.toggle()
        let width:CGFloat = model.folded ? 40 : 286
        let height:CGFloat = model.folded ? 76 : min(630,screen.height-32)
        window.setFrame(NSRect(x:max(screen.minX,min(f.maxX,screen.maxX)-width),
                               y:max(screen.minY,min(f.midY-height/2,screen.maxY-height)),
                               width:width,height:height),display:true)
        window.orderFrontRegardless()
    }
    @objc func quit() {NSApp.terminate(nil)}
}

#if !PREVIEW
@main struct Main {
    static func main() {
        let app = NSApplication.shared
        let delegate = Delegate()
        app.setActivationPolicy(.accessory)
        app.delegate = delegate
        withExtendedLifetime(delegate) { app.run() }
    }
}
#endif
