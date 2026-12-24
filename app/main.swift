// AI Pulse: a small window around the page in this project, and a count in the menu bar.
// Opening it starts the page's server. Closing the window leaves the menu bar count and the alerts on; Quit stops everything.
import Cocoa
import UserNotifications
import WebKit

let home = URL(string: "http://127.0.0.1:5291/")!

/// The person's language comes from the engine, which holds every text (words/): the one chosen on the About page, or the Mac's.
let engine = Bundle.main.bundleURL.appendingPathComponent("Contents/MacOS/engine")
let spoken = ["-language", Locale.preferredLanguages.first ?? "en"]
var words = said()

func said() -> [String: Any] {
    let process = Process(), pipe = Pipe()
    process.executableURL = engine
    process.arguments = ["-words"] + spoken
    process.standardOutput = pipe
    process.standardError = FileHandle.nullDevice
    guard (try? process.run()) != nil else { return [:] }
    let text = pipe.fileHandleForReading.readDataToEndOfFile()
    return (try? JSONSerialization.jsonObject(with: text)) as? [String: Any] ?? [:]
}

func T(_ text: String, _ part: Any = "") -> String {
    (words[text] as? String ?? text).replacingOccurrences(of: "{0}", with: "\(part)")
}

/// A session that needs the person, as the server tells it.
struct Alert: Decodable {
    let key, page, title, text, link: String
    let stuck: Bool
    let newAt: Double
}

/// The strip above the page that moves the window.
final class Handle: NSView {
    override var mouseDownCanMoveWindow: Bool { true }
}

final class App: NSObject, NSApplicationDelegate, NSWindowDelegate, WKNavigationDelegate, WKScriptMessageHandler, UNUserNotificationCenterDelegate {
    let bar = NSStatusBar.system.statusItem(withLength: NSStatusItem.variableLength)
    let center = UNUserNotificationCenter.current()
    var alerts: [Alert] = []
    var told = Date().timeIntervalSince1970  // alerts newer than this are still to be shown
    var page = "#"  // where to go once the page is there
    var window: NSWindow!
    var web: WKWebView!
    var server: Process?
    var lifeline: Pipe?  // the server stops when this closes, even if the app is killed

    func applicationDidFinishLaunching(_ note: Notification) {
        let setup = WKWebViewConfiguration()
        setup.applicationNameForUserAgent = "AIPulseMac"  // the page leaves room for the window's buttons
        setup.userContentController.add(self, name: "allowAlerts")
        web = WKWebView(frame: .zero, configuration: setup)
        web.navigationDelegate = self
        web.allowsMagnification = true
        web.underPageBackgroundColor = .page
        window = NSWindow(contentRect: NSRect(x: 0, y: 0, width: 1240, height: 860),
                          styleMask: [.titled, .closable, .miniaturizable, .resizable, .fullSizeContentView], backing: .buffered, defer: false)
        window.title = "AI Pulse"
        window.titleVisibility = .hidden
        window.titlebarAppearsTransparent = true
        window.backgroundColor = .page
        window.minSize = NSSize(width: 380, height: 480)
        window.isReleasedWhenClosed = false
        window.delegate = self
        let frame = NSView(), handle = Handle()
        for view in [web!, handle] {
            view.translatesAutoresizingMaskIntoConstraints = false
            frame.addSubview(view)
            NSLayoutConstraint.activate([view.topAnchor.constraint(equalTo: frame.topAnchor), view.leadingAnchor.constraint(equalTo: frame.leadingAnchor),
                                         view.trailingAnchor.constraint(equalTo: frame.trailingAnchor)])
        }
        web.bottomAnchor.constraint(equalTo: frame.bottomAnchor).isActive = true
        handle.heightAnchor.constraint(equalToConstant: 26).isActive = true
        window.contentView = frame
        window.center()
        window.setFrameAutosaveName("main")

        center.delegate = self
        speak()
        center.requestAuthorization(options: [.alert, .sound]) { _, _ in }
        if CommandLine.arguments.contains("--about") { page = "#about" }  // an update the person asked for
        if CommandLine.arguments.contains("--quiet") {  // an update while the window was closed
            NSApp.setActivationPolicy(.accessory)
            open()
        } else {
            show()
        }
        let timer = Timer(timeInterval: 5, repeats: true) { [weak self] _ in self?.check() }
        timer.tolerance = 1
        RunLoop.main.add(timer, forMode: .common)
    }

    /// Everything around the page that has words.
    func speak() {
        let go = UNNotificationAction(identifier: "open", title: T("Open session"), options: .foreground)
        let later = UNNotificationAction(identifier: "later", title: T("Remind me in 10 minutes"))
        center.setNotificationCategories([UNNotificationCategory(identifier: "alert", actions: [go, later], intentIdentifiers: []),
                                          UNNotificationCategory(identifier: "elsewhere", actions: [later], intentIdentifiers: [])])
        NSApp.mainMenu = menu()
        count()
    }

    // MARK: The window

    func applicationShouldTerminateAfterLastWindowClosed(_ app: NSApplication) -> Bool { false }
    func applicationShouldHandleReopen(_ app: NSApplication, hasVisibleWindows: Bool) -> Bool { show(); return true }
    func windowWillClose(_ note: Notification) { NSApp.setActivationPolicy(.accessory) }  // only the menu bar is left

    @objc func show() {
        NSApp.setActivationPolicy(.regular)
        window.makeKeyAndOrderFront(nil)
        NSApp.activate(ignoringOtherApps: true)
        if web.url == nil { open() }
    }

    func show(_ place: String) {
        page = place
        if web.url != nil { turn() }
        show()
    }

    func turn() {
        web.callAsyncJavaScript("location.hash = place", arguments: ["place": page], in: nil, in: .page)
        page = "#"
    }

    func webView(_ web: WKWebView, didFinish navigation: WKNavigation!) {
        if page != "#" { turn() }
        tellPage()
    }

    /// macOS asks only once, in a corner of the screen, and takes no answer for a no. So the page says when notifications are off.
    func tellPage() {
        center.getNotificationSettings { [weak self] now in
            let off = now.authorizationStatus != .authorized || now.alertStyle == .none
            DispatchQueue.main.async { self?.web.evaluateJavaScript("window.alertsOff?.(\(off))") }
        }
    }

    /// The page's "Turn on", or its news: light or dark, or that another language was chosen.
    func userContentController(_ from: WKUserContentController, didReceive message: WKScriptMessage) {
        if let theme = message.body as? String, ["light", "dark"].contains(theme) {
            window.backgroundColor = theme == "dark" ? .night : .day
            web.underPageBackgroundColor = window.backgroundColor
            return
        }
        if message.body as? String == "language" {
            words = said()
            return speak()
        }
        NSWorkspace.shared.open(URL(string: "x-apple.systempreferences:com.apple.Notifications-Settings.extension?id=local.ai-pulse")!)
    }

    func applicationDidBecomeActive(_ note: Notification) { tellPage() }

    // MARK: Alerts

    func check() {
        if window.isVisible { tellPage() }
        let request = URLRequest(url: URL(string: "alerts?window=\(window.isVisible || window.isMiniaturized)", relativeTo: home)!, cachePolicy: .reloadIgnoringLocalCacheData, timeoutInterval: 4)
        URLSession.shared.dataTask(with: request) { [weak self] data, _, _ in
            guard let data, let found = try? JSONDecoder().decode([Alert].self, from: data) else { return }
            DispatchQueue.main.async { self?.take(found) }
        }.resume()
    }

    func take(_ found: [Alert]) {
        let gone = Set(alerts.map(\.key)).subtracting(found.map(\.key))
        if !gone.isEmpty {  // answered: its notification and reminder go too
            center.removeDeliveredNotifications(withIdentifiers: Array(gone))
            center.removePendingNotificationRequests(withIdentifiers: Array(gone))
        }
        for alert in found where alert.newAt > told {
            let content = UNMutableNotificationContent()
            content.title = alert.title
            content.body = alert.text
            content.sound = .default
            content.categoryIdentifier = alert.link.isEmpty ? "elsewhere" : "alert"
            content.userInfo = ["page": alert.page, "link": alert.link]
            center.add(UNNotificationRequest(identifier: alert.key, content: content, trigger: nil))
        }
        told = max(told, found.map(\.newAt).max() ?? 0)
        alerts = found
        count()
    }

    func userNotificationCenter(_ center: UNUserNotificationCenter, willPresent note: UNNotification) async -> UNNotificationPresentationOptions {
        [.banner, .list, .sound]
    }

    func userNotificationCenter(_ center: UNUserNotificationCenter, didReceive answer: UNNotificationResponse) async {
        let asked = answer.notification.request, info = asked.content.userInfo
        if answer.actionIdentifier == "later" {
            let wait = UNTimeIntervalNotificationTrigger(timeInterval: 600, repeats: false)
            try? await center.add(UNNotificationRequest(identifier: asked.identifier, content: asked.content, trigger: wait))
        } else if answer.actionIdentifier == "open", let link = URL(string: info["link"] as? String ?? "") {
            if ours(link) { await MainActor.run { _ = NSWorkspace.shared.open(link) } } else { await openInEditor(info["page"] as? String ?? "") }
        } else if answer.actionIdentifier == UNNotificationDefaultActionIdentifier {
            await MainActor.run { show(info["page"] as? String ?? "#") }
        }
    }

    /// The engine finds the editor's window; `page` is "#claude/<id>".
    func openInEditor(_ page: String) async {
        let parts = page.dropFirst().split(separator: "/", maxSplits: 1)
        guard parts.count == 2, var ask = URLComponents(url: home.appendingPathComponent("open"), resolvingAgainstBaseURL: false) else { return }
        ask.queryItems = [URLQueryItem(name: "tool", value: String(parts[0])), URLQueryItem(name: "id", value: String(parts[1]))]
        var request = URLRequest(url: ask.url!)
        request.httpMethod = "POST"
        request.setValue("1", forHTTPHeaderField: "X-AI-Pulse")
        _ = try? await URLSession.shared.data(for: request)
    }

    // MARK: The menu bar

    /// The app's pulse, and once something needs the person a yellow capsule with the number.
    func count() {
        let number = alerts.isEmpty ? "" : "\(alerts.count)"
        let words = NSAttributedString(string: number, attributes: [.font: NSFont.monospacedDigitSystemFont(ofSize: 12, weight: .semibold),
                                                                    .foregroundColor: NSColor(srgbRed: 0.12, green: 0.12, blue: 0.12, alpha: 1)])
        let width = number.isEmpty ? 18 : 32 + words.size().width
        let image = NSImage(size: NSSize(width: width, height: 18), flipped: true) { area in
            if !number.isEmpty {
                NSColor(srgbRed: 234 / 255, green: 179 / 255, blue: 8 / 255, alpha: 1).setFill()
                NSBezierPath(roundedRect: area, xRadius: 9, yRadius: 9).fill()
                words.draw(at: NSPoint(x: 25, y: (18 - words.size().height) / 2))
            }
            let left: CGFloat = number.isEmpty ? 1 : 8, scale: CGFloat = (number.isEmpty ? 16 : 14) / 24, top = (18 - 24 * scale) / 2
            let line = NSBezierPath()
            for (step, point) in [(3, 12), (7, 12), (10, 4), (14, 20), (17, 12), (21, 12)].enumerated() {
                let at = NSPoint(x: left + CGFloat(point.0) * scale, y: top + CGFloat(point.1) * scale)
                if step == 0 { line.move(to: at) } else { line.line(to: at) }
            }
            line.lineWidth = 1.5
            line.lineCapStyle = .round
            line.lineJoinStyle = .round
            NSColor(srgbRed: 0.12, green: 0.12, blue: 0.12, alpha: 1).setStroke()
            line.stroke()
            return true
        }
        image.isTemplate = number.isEmpty
        bar.button?.image = image
        bar.button?.setAccessibilityLabel("AI Pulse, " + (alerts.isEmpty ? T("Nothing needs you") : T("Alerts: {0}", alerts.count)))

        let menu = NSMenu()
        func item(_ title: String, _ action: Selector?) -> NSMenuItem {
            let item = NSMenuItem(title: title, action: action, keyEquivalent: "")
            item.target = self
            menu.addItem(item)
            return item
        }
        if alerts.isEmpty { _ = item(T("Nothing needs you"), nil) }
        for alert in alerts.prefix(8) {
            let row = item(alert.title, #selector(pick))
            row.toolTip = alert.text
            row.representedObject = alert.page
        }
        menu.addItem(.separator())
        _ = item(T("Open AI Pulse"), #selector(show as () -> Void))
        menu.addItem(.separator())
        item(T("Quit AI Pulse"), #selector(NSApplication.terminate(_:))).target = NSApp
        bar.menu = menu
    }

    @objc func about() { show("#about") }
    @objc func pick(_ item: NSMenuItem) { show(item.representedObject as? String ?? "#") }

    // MARK: The page and its server

    /// Uses the page if it is already being served, starts it if not, then shows it.
    @objc func open() {
        Task { @MainActor in
            var state = await look()
            if state == .nothing {
                if server?.isRunning != true { start() }
                for _ in 0..<50 where state == .nothing && server?.isRunning == true {
                    try? await Task.sleep(nanoseconds: 100_000_000)
                    state = await look()
                }
            }
            switch state {
            case .ours: if web.url?.host == home.host { web.reload() } else { web.load(URLRequest(url: home)) }
            case .other: fail(T("Another program is using this page's address (port {0}). Close it, then try again.", 5291))
            case .nothing: fail(T("The page could not start. The reason is in {0}.", "Library/Logs/AI Pulse.log"))
            }
        }
    }

    enum Found { case ours, other, nothing }

    func look() async -> Found {
        var request = URLRequest(url: home, cachePolicy: .reloadIgnoringLocalCacheData, timeoutInterval: 2)
        request.httpMethod = "GET"
        do {
            let (_, answer) = try await URLSession.shared.data(for: request)
            let name = (answer as? HTTPURLResponse)?.value(forHTTPHeaderField: "Server") ?? ""
            return name.hasPrefix("dashboard") ? .ours : .other
        } catch let error as URLError where error.code == .cannotConnectToHost {
            return .nothing
        } catch {
            return .other
        }
    }

    func start() {
        let process = Process(), pipe = Pipe()
        process.executableURL = engine
        process.arguments = ["-with-app"] + spoken
        process.standardInput = pipe
        let log = FileManager.default.homeDirectoryForCurrentUser.appendingPathComponent("Library/Logs/AI Pulse.log")
        FileManager.default.createFile(atPath: log.path, contents: nil)
        if let file = try? FileHandle(forWritingTo: log) {
            process.standardOutput = file
            process.standardError = file
        }
        do { try process.run() } catch { return }
        (server, lifeline) = (process, pipe)
    }

    func fail(_ text: String) {
        let alert = NSAlert()
        alert.messageText = T("AI Pulse can't open")
        alert.informativeText = text
        alert.addButton(withTitle: T("Try again"))
        alert.addButton(withTitle: T("Quit"))
        if alert.runModal() == .alertFirstButtonReturn { open() } else { NSApp.terminate(nil) }
    }

    /// Only our own page loads here; "Open in Claude" and "Open in Codex" go to those apps.
    func webView(_ web: WKWebView, decidePolicyFor action: WKNavigationAction,
                 decisionHandler: @escaping (WKNavigationActionPolicy) -> Void) {
        guard let url = action.request.url else { return decisionHandler(.cancel) }
        if url.scheme == home.scheme, url.host == home.host, url.port == home.port { return decisionHandler(.allow) }
        if ours(url) { NSWorkspace.shared.open(url) }
        decisionHandler(.cancel)
    }

    func ours(_ link: URL) -> Bool { ["claude", "codex"].contains(link.scheme) }

    func webViewWebContentProcessDidTerminate(_ web: WKWebView) { open() }

    @objc func larger() { web.pageZoom = min(web.pageZoom + 0.1, 2) }
    @objc func smaller() { web.pageZoom = max(web.pageZoom - 0.1, 0.6) }
    @objc func actualSize() { web.pageZoom = 1 }

    func menu() -> NSMenu {
        let bar = NSMenu()
        func add(_ title: String, _ items: [NSMenuItem]) {
            let item = NSMenuItem(), menu = NSMenu(title: title)
            items.forEach(menu.addItem)
            item.submenu = menu
            bar.addItem(item)
        }
        func item(_ title: String, _ action: Selector, _ key: String, mine: Bool = false) -> NSMenuItem {
            let item = NSMenuItem(title: title, action: action, keyEquivalent: key)
            if mine { item.target = self }
            return item
        }
        add("AI Pulse", [item(T("About AI Pulse"), #selector(about), "", mine: true), .separator(),
                            item(T("Hide AI Pulse"), #selector(NSApplication.hide(_:)), "h"), .separator(),
                            item(T("Quit AI Pulse"), #selector(NSApplication.terminate(_:)), "q")])
        add(T("Edit"), [item(T("Copy"), #selector(NSText.copy(_:)), "c"), item(T("Select All"), #selector(NSText.selectAll(_:)), "a")])
        add(T("View"), [item(T("Reload"), #selector(open), "r", mine: true), .separator(),
                     item(T("Actual Size"), #selector(actualSize), "0", mine: true),
                     item(T("Zoom In"), #selector(larger), "+", mine: true), item(T("Zoom Out"), #selector(smaller), "-", mine: true)])
        add(T("Window"), [item(T("Minimize"), #selector(NSWindow.performMiniaturize(_:)), "m"),
                       item(T("Close"), #selector(NSWindow.performClose(_:)), "w")])
        return bar
    }
}

extension NSColor {
    /// The page's own background (--bg in page.css), so the window has no edge around it.
    static let page = NSColor(name: nil) { look in
        look.bestMatch(from: [.aqua, .darkAqua]) == .darkAqua
            ? .night : .day
    }
    static let night = NSColor(srgbRed: 19 / 255, green: 21 / 255, blue: 20 / 255, alpha: 1)
    static let day = NSColor(srgbRed: 238 / 255, green: 242 / 255, blue: 239 / 255, alpha: 1)
}

let app = NSApplication.shared
let delegate = App()
app.delegate = delegate
app.run()
