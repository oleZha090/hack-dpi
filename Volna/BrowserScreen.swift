import SwiftUI
import WebKit

struct BrowserScreen: View {
    let service: Service
    @ObservedObject var relay: LocalRelay
    @Environment(\.dismiss) private var dismiss
    @StateObject private var page = BrowserPage()

    var body: some View {
        VStack(spacing: 0) {
            HStack {
                Button { dismiss() } label: {
                    Image(systemName: "xmark").frame(width: 44, height: 44)
                }.accessibilityLabel("Закрыть")
                Spacer()
                VStack(spacing: 2) {
                    Text(page.host ?? service.url.host ?? service.rawValue)
                        .font(.subheadline.bold()).lineLimit(1).truncationMode(.middle)
                    Text("Разделено \(relay.splits) · Ошибок \(relay.errors)")
                        .font(.caption2.monospacedDigit()).foregroundStyle(.secondary)
                }
                Spacer()
                Button { page.reload() } label: {
                    Image(systemName: "arrow.clockwise").frame(width: 44, height: 44)
                }.accessibilityLabel("Обновить")
            }
            .padding(.horizontal, 6)
            .padding(.vertical, 4)
            ZStack {
                WebContent(page: page, url: service.url, store: relay.store)
                if let failure = page.failure {
                    Color.ink
                    VStack(spacing: 16) {
                        Image(systemName: "wifi.exclamationmark").font(.largeTitle).foregroundStyle(Color.sea)
                        Text("Страница недоступна").font(.title2.bold())
                        Text(failure).font(.subheadline).foregroundStyle(.secondary)
                        Text("Попробуй другую паузу на главном экране.").font(.subheadline)
                        Button("Повторить") { page.reload() }.buttonStyle(.bordered)
                        Button("К выбору режима") { dismiss() }
                    }
                    .multilineTextAlignment(.center).padding(24)
                } else if page.loading {
                    ProgressView().padding(16).background(.regularMaterial, in: Circle())
                        .allowsHitTesting(false)
                }
            }
            HStack {
                Button { page.web?.goBack() } label: {
                    Image(systemName: "chevron.left").frame(width: 44, height: 44)
                }.disabled(!page.canGoBack).accessibilityLabel("Назад")
                Spacer()
                Button(service.rawValue) { page.openStart() }.font(.subheadline.bold())
                Spacer()
                Button { page.web?.goForward() } label: {
                    Image(systemName: "chevron.right").frame(width: 44, height: 44)
                }.disabled(!page.canGoForward).accessibilityLabel("Вперёд")
            }.padding(.horizontal, 12)
        }
        .background(Color.ink)
        .task {
            while !Task.isCancelled {
                relay.refresh()
                do { try await Task.sleep(for: .seconds(1)) } catch { break }
            }
        }
    }
}

@MainActor
private final class BrowserPage: NSObject, ObservableObject, WKNavigationDelegate, WKUIDelegate {
    weak var web: WKWebView?
    var startURL: URL?
    @Published var failure: String?
    @Published var loading = false
    @Published var host: String?
    @Published var canGoBack = false
    @Published var canGoForward = false

    func openStart() {
        guard let startURL else { return }
        web?.load(URLRequest(url: startURL))
    }

    func reload() {
        if web?.url == nil || failure != nil { openStart() } else { web?.reload() }
    }

    func webView(_ webView: WKWebView, decidePolicyFor action: WKNavigationAction,
                 decisionHandler: @escaping (WKNavigationActionPolicy) -> Void) {
        let scheme = action.request.url?.scheme?.lowercased()
        if scheme == "https" || (action.targetFrame?.isMainFrame == false && ["about", "blob", "data"].contains(scheme ?? "")) {
            decisionHandler(.allow)
        } else {
            decisionHandler(.cancel)
        }
    }

    func webView(_ webView: WKWebView, createWebViewWith configuration: WKWebViewConfiguration,
                 for action: WKNavigationAction, windowFeatures: WKWindowFeatures) -> WKWebView? {
        if action.targetFrame == nil && action.request.url?.scheme == "https" {
            webView.load(action.request)
        }
        return nil
    }

    func webView(_ webView: WKWebView, didStartProvisionalNavigation navigation: WKNavigation!) {
        failure = nil
        loading = true
    }

    func webView(_ webView: WKWebView, didCommit navigation: WKNavigation!) {
        host = webView.url?.host
    }

    func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
        loading = false
        canGoBack = webView.canGoBack
        canGoForward = webView.canGoForward
    }

    private func report(_ error: Error) {
        let ns = error as NSError
        if ns.domain == NSURLErrorDomain && ns.code == NSURLErrorCancelled { return }
        loading = false
        failure = ns.localizedDescription
    }

    func webView(_ webView: WKWebView, didFail navigation: WKNavigation!, withError error: Error) {
        report(error)
    }

    func webView(_ webView: WKWebView, didFailProvisionalNavigation navigation: WKNavigation!, withError error: Error) {
        report(error)
    }

    func webViewWebContentProcessDidTerminate(_ webView: WKWebView) {
        loading = false
        failure = "iOS остановила процесс страницы."
    }
}

private struct WebContent: UIViewRepresentable {
    let page: BrowserPage
    let url: URL
    let store: WKWebsiteDataStore

    func makeUIView(context: Context) -> WKWebView {
        let config = WKWebViewConfiguration()
        config.websiteDataStore = store
        config.allowsInlineMediaPlayback = true
        let browser = WKWebView(frame: .zero, configuration: config)
        browser.navigationDelegate = page
        browser.uiDelegate = page
        browser.allowsBackForwardNavigationGestures = true
        page.web = browser
        page.startURL = url
        page.openStart()
        return browser
    }

    func updateUIView(_ uiView: WKWebView, context: Context) {}

    static func dismantleUIView(_ uiView: WKWebView, coordinator: ()) {
        uiView.navigationDelegate = nil
        uiView.uiDelegate = nil
        uiView.stopLoading()
    }
}
