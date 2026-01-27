#!/usr/bin/env python
import socket
import struct


def create_fcgi_header(type_num, request_id, content_length, padding_length):
    # Формат заголовка: Version(1), Type(1), ReqID(2), ContentLen(2), Padding(1), Reserved(1)
    return struct.pack(
        "!BBHHBB", 1, type_num, request_id, content_length, padding_length, 0
    )


def create_fcgi_begin_request(request_id):
    # Роль FCGI_RESPONDER = 1
    body = struct.pack("!HB5B", 1, 0, 0, 0, 0, 0, 0)
    return create_fcgi_header(1, request_id, len(body), 0) + body


def create_fcgi_params(request_id, params):
    body = b""
    for key, value in params.items():
        k_len = len(key)
        v_len = len(value)
        # Упрощенная кодировка длины (для длин < 128 байт)
        body += struct.pack("BB", k_len, v_len) + key.encode() + value.encode()

    # Заголовок параметров + сами параметры + пустой заголовок (маркер конца параметров)
    header = create_fcgi_header(4, request_id, len(body), 0)
    end_header = create_fcgi_header(4, request_id, 0, 0)
    return header + body + end_header


def create_fcgi_stdin(request_id):
    # Пустой STDIN означает конец потока входных данных
    return create_fcgi_header(5, request_id, 0, 0)


def send_request(host, port, script_path, timeout=60.0):
    req_id = 1
    params = {
        "SCRIPT_FILENAME": script_path,
        "REQUEST_METHOD": "GET",
        "QUERY_STRING": "",
        "REMOTE_ADDR": "127.0.0.1",
    }

    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as s:
        s.settimeout(timeout)
        s.connect((host, port))

        # 1. Начало запроса
        s.sendall(create_fcgi_begin_request(req_id))
        # 2. Передача параметров (ENV)
        s.sendall(create_fcgi_params(req_id, params))
        # 3. Закрытие потока ввода
        s.sendall(create_fcgi_stdin(req_id))

        # 4. Чтение ответа
        response = b""
        while True:
            header_data = s.recv(8)
            if not header_data:
                break

            _, type_num, _, content_len, padding_len, _ = struct.unpack(
                "!BBHHBB", header_data
            )

            # print("type=", type_num, "length=", content_len)

            content = s.recv(content_len)
            # s.recv(padding_len)  # Пропускаем padding
            # if type_num == 6:  # FCGI_STDOUT
            #     response += content
            # elif type_num == 3:  # FCGI_END_REQUEST
            #     break
            response += content

        print(response.decode(errors="ignore"))


if __name__ == "__main__":
    import sys

    host, port, *_ = sys.argv[1:] + [None, None]
    host = host or "127.0.0.1"
    port = int(port or 9000)
    print("checking", host, port)

    # Указываем путь к файлу внутри контейнера!
    send_request(host, port, "index.php")
