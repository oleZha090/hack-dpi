import SwiftUI
import Network
import WebKit

@main
struct VolnaApp: App {
    var body: some Scene {
        WindowGroup {
            HomeView()
                .tint(.sea)
                .preferredColorScheme(.dark)
        }
    }
}

enum Service: String, CaseIterable, Identifiable {
    case telegram = "Telegram"
    case youtube = "YouTube"
    case instagram = "Instagram"

    var id: String { rawValue }
    var url: URL {
        switch self {
        case .telegram: return URL(string: "https://web.telegram.org/k/")!
        case .youtube: return URL(string: "https://m.youtube.com/")!
        case .instagram: return URL(string: "https://www.instagram.com/")!
        }
    }

    var symbol: String {
        switch self {
        case .telegram: return "paperplane.fill"
        case .youtube: return "play.fill"
        case .instagram: return "camera.fill"
        }
    }

    var color: Color {
        switch self {
        case .telegram: return Color(red: 0.28, green: 0.73, blue: 1)
        case .youtube: return Color(red: 1, green: 0.36, blue: 0.38)
        case .instagram: return Color(red: 1, green: 0.5, blue: 0.78)
        }
    }
}

@MainActor
final class LocalRelay: ObservableObject {
    @Published private(set) var port: UInt16?
    @Published private(set) var failedToStart = false
    @Published private(set) var connections: Int64 = 0
    @Published private(set) var splits: Int64 = 0
    @Published private(set) var errors: Int64 = 0
    let store = WKWebsiteDataStore.default()

    func start(delay: Int) {
        let result = VolnaStart(Int32(delay))
        guard result > 0, let number = UInt16(exactly: result),
              let endpointPort = NWEndpoint.Port(rawValue: number) else {
            stop()
            failedToStart = true
            return
        }
        let endpoint = NWEndpoint.hostPort(host: "127.0.0.1", port: endpointPort)
        var proxy = ProxyConfiguration(httpCONNECTProxy: endpoint, tlsOptions: nil)
        proxy.allowFailover = false
        store.proxyConfigurations = [proxy]
        failedToStart = false
        port = number
        refresh()
    }

    func stop() {
        port = nil
        VolnaStop()
        store.proxyConfigurations = []
    }

    func refresh() {
        guard port != nil else { return }
        var a: Int64 = 0, b: Int64 = 0, c: Int64 = 0
        VolnaStats(&a, &b, &c)
        connections = a
        splits = b
        errors = c
    }
}
