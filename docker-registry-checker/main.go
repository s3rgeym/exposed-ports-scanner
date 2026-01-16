package main

import (
	"fmt"
	"net/http"
	"os"
	"time"
)

func checkRegistry(url string) {
	// Создаем клиент с коротким таймаутом, чтобы не ждать вечно
	client := http.Client{
		Timeout: 3 * time.Second,
	}

	// Формируем эндпоинт проверки API V2
	// fullURL := fmt.Sprintf("http://%s/v2/", url)

	fmt.Printf("📡 Проверка реестра: %s\n", url)

	resp, err := client.Get(url)
	if err != nil {
		fmt.Printf("❌ Реестр недоступен: %v\n", err)
		return
	}
	defer resp.Body.Close()

	// Проверяем статус-коды
	switch resp.StatusCode {
	case http.StatusOK:
		fmt.Println("✅ [READY] Реестр работает и доступен.")
		// Проверяем заголовок, который подтверждает, что это именно Docker Registry
		if resp.Header.Get("Docker-Distribution-Api-Version") != "" {
			fmt.Println("ℹ️  Подтверждено: Это Docker Registry API V2.")
		}
	case http.StatusUnauthorized:
		fmt.Println("🔒 [AUTH] Реестр доступен, но требует авторизацию (401).")
	default:
		fmt.Printf("⚠️  Реестр вернул неожиданный статус: %d %s\n", resp.StatusCode, resp.Status)
	}
}

func main() {
	address := "127.0.0.1:5000"
	if len(os.Args) > 1 {
		address = os.Args[1]
	}

	checkRegistry(address)
}
