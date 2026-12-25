import SwiftUI
import WebKit

extension Color {
    static let sea = Color(red: 0.36, green: 0.95, blue: 0.81)
    static let ink = Color(red: 0.035, green: 0.064, blue: 0.10)
    static let panel = Color(red: 0.073, green: 0.106, blue: 0.15)
}

struct HomeView: View {
    @StateObject private var relay = LocalRelay()
    @AppStorage("delay") private var delay = 10
    @State private var selected: Service?
    @State private var showHelp = false
    @State private var clearData = false
    @State private var clearing = false

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 22) {
                HStack {
                    Image(systemName: "water.waves").foregroundStyle(Color.sea)
                    Text("Волна").font(.largeTitle.bold())
                    Spacer()
                    Button { showHelp = true } label: {
                        Image(systemName: "info.circle").font(.title2).frame(width: 44, height: 44)
                    }.accessibilityLabel("Как это работает")
                }

                statusCard
                VStack(alignment: .leading, spacing: 10) {
                    Text("Веб-версии").font(.title3.bold())
                    ForEach(Service.allCases) { service in
                        Button {
                            selected = service
                        } label: {
                            HStack(spacing: 14) {
                                Image(systemName: service.symbol)
                                    .font(.title3)
                                    .foregroundStyle(service.color)
                                    .frame(width: 44, height: 44)
                                    .background(service.color.opacity(0.13), in: .rect(cornerRadius: 14))
                                VStack(alignment: .leading, spacing: 3) {
                                    Text(service.rawValue).font(.headline)
                                    Text(service.url.host ?? "").font(.caption).foregroundStyle(.secondary)
                                }
                                Spacer()
                                Image(systemName: "chevron.right").font(.footnote.bold()).foregroundStyle(.secondary)
                            }
                            .padding(12)
                            .padding(.trailing, 6)
                            .background(Color.panel, in: .rect(cornerRadius: 20))
                        }
                        .buttonStyle(.plain)
                        .disabled(relay.port == nil || clearing)
                        .opacity(relay.port == nil || clearing ? 0.45 : 1)
                    }
                }
                VStack(alignment: .leading, spacing: 10) {
                    Text("Пауза при подключении").font(.headline)
                    Picker("Пауза", selection: $delay) {
                        Text("Без деления").tag(0)
                        Text("10 мс").tag(10)
                        Text("35 мс").tag(35)
                    }
                    .pickerStyle(.segmented)
                    .onChange(of: delay) { _, value in
                        if relay.port != nil { relay.start(delay: value) }
                    }
                    Text("Обработка действует только внутри «Волны». Смена режима сбрасывает счётчики.")
                        .font(.footnote).foregroundStyle(.secondary)
                }
                Button(clearing ? "Очистка…" : "Очистить данные сайтов") { clearData = true }
                    .font(.subheadline)
                    .disabled(clearing)
            }
            .padding(.horizontal, 20)
            .padding(.vertical, 16)
            .frame(maxWidth: 560)
            .frame(maxWidth: .infinity)
        }
        .background(Color.ink.ignoresSafeArea())
        .task {
            if relay.port == nil { relay.start(delay: delay) }
        }
        .fullScreenCover(item: $selected, onDismiss: { relay.refresh() }) { service in
            BrowserScreen(service: service, relay: relay)
        }
        .sheet(isPresented: $showHelp) { HelpView() }
        .alert("Удалить данные трёх сайтов?", isPresented: $clearData) {
            Button("Отмена", role: .cancel) {}
            Button("Удалить", role: .destructive) {
                clearing = true
                relay.store.removeData(ofTypes: WKWebsiteDataStore.allWebsiteDataTypes(), modifiedSince: .distantPast) {
                    clearing = false
                }
            }
        } message: {
            Text("Удалятся сеансы входа, кэш и хранилища сайтов в «Волне». Данные Safari сохранятся.")
        }
    }

    private var statusCard: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack {
                VStack(alignment: .leading, spacing: 6) {
                    Label("Локальный прокси", systemImage: "iphone")
                        .font(.subheadline).foregroundStyle(Color.sea)
                    Text(relay.port != nil ? "Запущен" : (relay.failedToStart ? "Ошибка запуска" : "Остановлен"))
                        .font(.title2.bold())
                }
                Spacer()
                Button {
                    if relay.port == nil { relay.start(delay: delay) } else { relay.stop() }
                } label: {
                    Image(systemName: "power").font(.title2.weight(.semibold))
                        .frame(width: 52, height: 52)
                        .foregroundStyle(Color.ink)
                        .background(relay.port != nil ? Color.sea : Color.white, in: Circle())
                }.accessibilityLabel(relay.port == nil ? "Запустить прокси" : "Остановить прокси")
            }
            Waves().frame(height: 52).opacity(relay.port == nil ? 0.25 : 1)
            HStack {
                metric("Соединений", relay.connections)
                Spacer()
                metric("Разделено", relay.splits)
                Spacer()
                metric("Ошибок", relay.errors)
            }
        }
        .padding(20)
        .background(LinearGradient(colors: [Color(red: 0.06, green: 0.23, blue: 0.24), .panel],
                                   startPoint: .topLeading, endPoint: .bottomTrailing), in: .rect(cornerRadius: 26))
    }

    private func metric(_ name: String, _ value: Int64) -> some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(value.formatted()).font(.title3.monospacedDigit().bold())
            Text(name).font(.caption).foregroundStyle(.secondary)
        }
    }
}

private struct Waves: View {
    var body: some View {
        Canvas { context, size in
            for line in 0..<13 {
                let t = CGFloat(line) / 12
                var path = Path()
                for x in 0...140 {
                    let u = CGFloat(x) / 140
                    let envelope = sin(u * .pi)
                    let wave = sin(3.2 * .pi * u + 2.8 * t) * envelope
                    let point = CGPoint(x: size.width * u, y: size.height * (0.50 + 0.37 * wave + (t - 0.5) * 0.21))
                    if x == 0 { path.move(to: point) } else { path.addLine(to: point) }
                }
                context.stroke(path, with: .color(Color.sea.opacity(0.18 + Double(t) * 0.62)), lineWidth: 1)
            }
        }.accessibilityHidden(true)
    }
}

private struct HelpView: View {
    @Environment(\.dismiss) private var dismiss
    var body: some View {
        NavigationStack {
            List {
                Section("Как проверить") {
                    Text("Открой сайт с паузой 10 мс. Если он не загрузился, закрой страницу и попробуй 35 мс. Для сравнения выбери «Без деления».")
                    Text("«Разделено» показывает число попыток отправить начало TLS в два приёма. Рост счётчика не гарантирует доступ. «Ошибок» учитывает сбои подключения к серверу, включая DNS.")
                }
                Section("Ограничения") {
                    Text("Это веб-версии. Трафик других приложений не меняется. Фильтрация по IP, DNS, ограничения входа и часть видеопотоков могут помешать работе.")
                    Text("Некоторые сервисы запрещают вход во встроенных браузерах. Ссылки на внешние домены ограничены.")
                }
                Section("Приватность") {
                    Text("Прокси работает на этом iPhone, не меняет внешний IP и не расшифровывает HTTPS. Сеансы входа хранятся в WebKit на устройстве.")
                }
            }
            .navigationTitle("О «Волне»")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar { Button("Готово") { dismiss() } }
        }
    }
}
