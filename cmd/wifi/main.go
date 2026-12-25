package main

import (
	"flag"
	"fmt"
	"local/volna/internal/relay"
	"log"
	"net/netip"
	"os"
	"os/signal"
	"time"
)

func main() {
	bind := flag.String("mac", "", "Wi-Fi IPv4 компьютера")
	phone := flag.String("phone", "", "Wi-Fi IPv4 телефона")
	gap := flag.Int("delay", 10, "пауза в мс (0–100)")
	flag.Parse()
	ip, err := netip.ParseAddr(*bind)
	peer, peerErr := netip.ParseAddr(*phone)
	if err != nil || peerErr != nil || !ip.Is4() || !peer.Is4() || !ip.IsPrivate() || !peer.IsPrivate() || ip == peer || *gap < 0 || *gap > 100 {
		log.Fatal("Укажи разные частные IPv4, например -mac 192.168.1.5 -phone 192.168.1.8 и паузу от 0 до 100 мс")
	}
	proxy, err := relay.Start(netip.AddrPortFrom(ip, 8787), peer, time.Duration(*gap)*time.Millisecond)
	if err != nil {
		log.Fatal(err)
	}
	defer proxy.Close()
	fmt.Printf("URL для автопрокси iPhone в домашней сети\nhttp://%s/volna.pac\nCtrl+C для остановки\n", proxy.Address())
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			fmt.Printf("\rСоединений %d · Разделено %d · Ошибок подключения %d   ", proxy.Connections.Load(), proxy.Splits.Load(), proxy.Failures.Load())
		}
	}
}
