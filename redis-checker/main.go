package main

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"strings"
	"time"
)

func checkRedisAuth(address string) {
	// 1. Устанавливаем TCP соединение с таймаутом
	conn, err := net.DialTimeout("tcp", address, 5*time.Second)
	if err != nil {
		fmt.Printf("❌ Ошибка подключения: %v\n", err)
		return
	}
	defer conn.Close()

	// 2. Формируем команду PING в формате RESP (*1\r\n$4\r\nPING\r\n)
	// Это массив из 1 элемента, который является строкой "PING" длиной 4 символа
	fmt.Fprintf(conn, "*1\r\n$4\r\nPING\r\n")

	// 3. Читаем ответ от сервера
	reader := bufio.NewReader(conn)
	line, err := reader.ReadString('\n')
	if err != nil {
		fmt.Printf("❌ Ошибка чтения: %v\n", err)
		return
	}

	line = strings.TrimSpace(line)

	// 4. Анализируем первый байт ответа (RESP идентификатор)
	switch line[0] {
	case '+': // Simple String
		if line == "+PONG" {
			fmt.Println("✅ [OPEN] Авторизация не требуется. Сервер ответил PONG.")
		} else {
			fmt.Printf("❓ Странный ответ: %s\n", line)
		}
	case '-': // Error
		if strings.Contains(line, "NOAUTH") {
			fmt.Println("🔒 [AUTH REQUIRED] Сервер требует пароль (NOAUTH).")
		} else if strings.Contains(line, "WRONGPASS") {
			fmt.Println("🔑 [WRONG PASS] Пароль неверный.")
		} else {
			fmt.Printf("🚫 Ошибка сервера: %s\n", line)
		}
	default:
		fmt.Printf("⚠️ Неизвестный формат протокола: %s\n", line)
	}
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Использование: go run main.go <host:port>")
		fmt.Println("Пример: go run main.go 127.0.0.1:6379")
		return
	}

	addr := os.Args[1]
	fmt.Printf("🔍 Проверка Redis по адресу %s...\n", addr)
	checkRedisAuth(addr)
}
