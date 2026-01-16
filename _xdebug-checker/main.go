package main

import (
	"encoding/xml"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

// Структура для проверки честного XML от Xdebug
type XdebugInit struct {
	XMLName         xml.Name `xml:"init"`
	AppID           string   `xml:"appid,attr"`
	IdeKey          string   `xml:"idekey,attr"`
	Language        string   `xml:"language,attr"`
	ProtocolVersion string   `xml:"protocol_version,attr"`
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("❌ Укажи URL! Пример: go run main.go http://localhost:8080")
		return
	}

	targetUrl := os.Args[1]
	xdPort := "9003" // Дефолт порта дебага
	if len(os.Args) > 2 {
		xdPort = os.Args[2]
	}

	// 1. Начинаем слушать порт (как IDE)
	listener, err := net.Listen("tcp", ":"+xdPort)
	if err != nil {
		fmt.Printf("❌ Не могу занять порт %s (возможно, IDE уже запущена): %v\n", xdPort, err)
		return
	}
	defer listener.Close()

	fmt.Printf("⏳ Слушаю порт %s и жду коннекта от Xdebug...\n", xdPort)

	// Канал для передачи данных из горутины
	resultChan := make(chan string)
	errChan := make(chan error)

	// 2. Запускаем ожидание коннекта в фоне
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			errChan <- err
			return
		}
		defer conn.Close()

		// Читаем пакет
		conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		buf := make([]byte, 4096)
		n, err := conn.Read(buf)
		if err != nil {
			errChan <- err
			return
		}
		resultChan <- string(buf[:n])
	}()

	// Даем серверу чуть-чу-у-уть времени подняться
	time.Sleep(200 * time.Millisecond)

	// 3. Делаем запрос на главную, чтобы спровоцировать Xdebug
	fmt.Printf("🌍 Дергаю главную страницу: %s\n", targetUrl)
	go func() {
		client := http.Client{Timeout: 5 * time.Second}
		_, _ = client.Get(targetUrl) // Ошибка тут не важна, нам нужен сам факт обращения к PHP
	}()

	// 4. Ждем ответа от нашего порта
	select {
	case rawData := <-resultChan:
		// Ищем начало XML (Xdebug шлет мусор в первых байтах)
		xmlStart := strings.Index(rawData, "<?xml")
		if xmlStart == -1 {
			fmt.Println("⚠️  Данные пришли, но это не XML Xdebug.")
			return
		}

		var initData XdebugInit
		if err := xml.Unmarshal([]byte(rawData[xmlStart:]), &initData); err != nil {
			fmt.Printf("❌ Пришел кривой XML: %v\n", err)
			return
		}

		if initData.ProtocolVersion != "" {
			fmt.Println("\n✅ [XDEBUG ВЕРНУЛ ОТВЕТ]")
			fmt.Printf("🆔 Процесс PHP (PID): %s\n", initData.AppID)
			fmt.Printf("🔑 IDE Key:          %s\n", initData.IdeKey)
			fmt.Printf("📜 Протокол:         DBGp %s\n", initData.ProtocolVersion)
			fmt.Println("------------------------------------------")
		}

	case err := <-errChan:
		fmt.Printf("❌ Ошибка при ожидании: %v\n", err)

	case <-time.After(5 * time.Second):
		fmt.Println("⌛ Тайм-аут: запрос на сайт ушел, но Xdebug на порт не постучался.")
		fmt.Println("👉 Проверь xdebug.mode=debug и xdebug.client_host в php.ini")
	}
}
