package main

import (
	"fmt"
	"net/http"
	"os"
	"time"
)

func main() {
	// Проверяем аргументы: программа <хост> <логин> <пароль>
	if len(os.Args) < 2 {
		fmt.Println("Использование: go run main.go <host:port> [user] [password]")
		fmt.Println("Пример: go run main.go localhost:9200 elastic mypassword")
		return
	}

	url := os.Args[1]
	//url := fmt.Sprintf("http://%s/", addr)

	client := http.Client{Timeout: 5 * time.Second}

	// Создаем запрос (но пока не отправляем)
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		fmt.Printf("❌ Ошибка создания запроса: %v\n", err)
		return
	}

	// Если переданы логин и пароль — добавляем Basic Auth
	if len(os.Args) >= 4 {
		user := os.Args[2]
		pass := os.Args[3]
		req.SetBasicAuth(user, pass)
		fmt.Printf("🔑 Проверка с авторизацией (%s:******)...\n", user)
	} else {
		fmt.Println("🔍 Проверка без авторизации...")
	}

	// Выполняем запрос
	resp, err := client.Do(req)
	if err != nil {
		fmt.Printf("❌ Ошибка соединения: %v\n", err)
		return
	}
	defer resp.Body.Close()

	// Анализируем ответ
	switch resp.StatusCode {
	case http.StatusOK:
		fmt.Println("✅ [SUCCESS] Доступ разрешен (200 OK).")
	case http.StatusUnauthorized:
		fmt.Println("🔒 [DENIED] Ошибка 401: Неверный логин/пароль или требуется авторизация.")
	case http.StatusForbidden:
		fmt.Println("🚫 [FORBIDDEN] Ошибка 403: У пользователя недостаточно прав.")
	default:
		fmt.Printf("⚠️  Сервер вернул код: %d %s\n", resp.StatusCode, resp.Status)
	}
}
