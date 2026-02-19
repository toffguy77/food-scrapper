# food-scrapper

Скрапер базы продуктов питания с сайта [health-diet.ru](https://health-diet.ru/table_calorie/) для трекера питания.

Собирает ~3000+ продуктов и готовых блюд с полным химическим составом (КБЖУ, витамины, минералы, аминокислоты, жирные кислоты) и сохраняет в PostgreSQL + JSON-бэкап.

## Требования

- Go 1.21+
- PostgreSQL (доступ к кластеру)

## Установка

```bash
git clone <repo-url>
cd food-scrapper
go mod download
```

## Настройка

Создайте файл `.env` в корне проекта:

```env
DB_HOST=your-host.example.com
DB_PORT=6432
DB_USER=your-user
DB_PASSWORD=your-password
DB_NAME=your-db
DB_SSL_MODE=require
```

## Запуск

```bash
# Полный скрапинг (все категории, ~1-2 часа)
go run .

# Или собрать бинарник
go build -o food-scrapper .
./food-scrapper
```

Скрапер:
1. Подключается к БД и создаёт таблицы (если не существуют)
2. Собирает категории продуктов и готовых блюд
3. Для каждой категории — собирает список продуктов с КБЖУ
4. Для каждого продукта — заходит на детальную страницу, собирает витамины, минералы, аминокислоты, жирные кислоты
5. Записывает в PostgreSQL
6. Сохраняет JSON-бэкап в `data/products.json`

Прогресс выводится в лог каждые 100 продуктов.

## Rate limiting

- 1 запрос в 1-2 секунды (случайная задержка)
- При ~3000 продуктах полный прогон занимает 1-2 часа

## Очистка данных

Удалить все данные из БД:

```bash
go run ./cmd/cleanup/
```

## Схема БД

Таблицы создаются в схеме `public`:

- **categories** — категории (food/meal)
- **products** — продукты с КБЖУ, клетчаткой, водой
- **nutrients** — детальный состав (витамины, минералы, аминокислоты, жирные кислоты)

Все значения на 100г продукта.

## Запуск на сервере

```bash
# Скопировать проект на сервер
scp -r . user@server:/path/to/food-scrapper/

# На сервере
cd /path/to/food-scrapper
nano .env  # заполнить креды БД

# Запуск в фоне через nohup
nohup go run . > scrape.log 2>&1 &

# Следить за прогрессом
tail -f scrape.log

# Или через screen/tmux
tmux new -s scraper
go run .
# Ctrl+B, D — отключиться
# tmux attach -t scraper — вернуться
```
