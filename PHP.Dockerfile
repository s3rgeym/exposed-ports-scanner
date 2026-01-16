FROM php:8.2-fpm-alpine

# 1. Устанавливаем системные пакеты напрямую (без переменных, чтобы исключить ошибки)
RUN apk add --no-cache \
  autoconf \
  g++ \
  make \
  linux-headers

# 2. Обновляем каналы PECL и ставим Xdebug
RUN pecl update-channels && \
  pecl install xdebug-3.3.1 && \
  docker-php-ext-enable xdebug

# 3. Чистим за собой (необязательно, но полезно)
RUN rm -rf /tmp/pear

WORKDIR /var/www/html
