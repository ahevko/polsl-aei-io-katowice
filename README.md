# System Monitorowania i Analizy Wydatków na Subskrypcje

Projekt zaliczeniowy z przedmiotu Inżynieria Oprogramowania (Politechnika Śląska, AEI, Semestr 5, 2026/2027).

Aplikacja webowa do monitorowania i analizy subskrypcji (np. Netflix, Spotify, chmura): pokazuje ile nas to kosztuje miesięcznie i rocznie, przypomnienia przed płatnością, historia płatności i podsumowania w jednej walucie.

Podział na warstwy:

| Warstwa                         | Katalog                                                                            |
| ------------------------------- | ---------------------------------------------------------------------------------- |
| Prezentacji - klient (SPA)      | `frontend/src` - React 19 + TypeScript + Vite                                      |
| Prezentacji - serwer (REST API) | `backend/internal/api`                                                             |
| Logiki biznesowej               | `backend/internal/service`, `internal/domain`, `internal/security`                 |
| Dostępu do danych i integracji  | `backend/internal/repository` (+ `memory`), `internal/currency`, `internal/notify` |
| Composition Root (DI)           | `backend/cmd/server/main.go`                                                       |

Backend używa wyłącznie biblioteki standardowej Go (brak `go get`).

## Zespół

- Piotr Krzywoń - Lider zespołu; frontend: lista i formularz subskrypcji, historia płatności; backend: historia płatności i eksport CSV
- Adrian Hevko - frontend: podstawa aplikacji, logowanie, podsumowanie kosztów; backend: waluty i obliczanie kosztów; tablica projektu
- Kamil Hibszer - backend: serwer, model danych, repozytoria, logowanie, API subskrypcji, Worker

## Technologie

- backend: Go (biblioteka standardowa)
- frontend: React + TypeScript (Vite)

## Organizacja

Zadania i postęp prac możliwe są do znalezienia w zakładce **Projects** tego repozytorium.
Dokumentacja etapów oddawana jest na PZE.

## Uruchomienie (tryb deweloperski - dwa terminale)

### Backend (Go 1.27.3)

```bash
# terminal 1 - backend: http://localhost:8080
cd backend
go run ./cmd/server
```

### Frontend (Node.js)

```bash
# terminal 2 - frontend: http://localhost:5173 (proxy /api -> :8080)
cd frontend
npm install
npm run dev
```

Otwórz http://localhost:5173 i zaloguj się kontem demo: **demo@example.com / demo1234** (tworzone automatycznie przy pierwszym starcie z 5 subskrypcjami w PLN/EUR/USD).

## Uruchomienie (tryb produkcyjny - jeden terminal)

```bash
cd frontend && npm install && npm run build && cd ..      # tworzy frontend/dist
cd backend && go run ./cmd/server                         # serwuje API i frontend: http://localhost:8080
```

## Flagi serwera

| Flaga              | Domyślnie          | Opis                                                                                 |
| ------------------ | ------------------ | ------------------------------------------------------------------------------------ |
| `-addr`            | `:8080`            | adres HTTP                                                                           |
| `-data`            | `data/data.json`   | plik danych; pusty (`-data ""`) = tylko pamięć                                       |
| `-static`          | `../frontend/dist` | katalog zbudowanego frontendu (pomijany, jeśli nie istnieje)                         |
| `-seed`            | `true`             | konto demonstracyjne                                                                 |
| `-dev`             | `true`             | endpointy demonstracyjne `/api/dev/*` (ręczne uruchomienie Workera, skrzynka e-mail) |
| `-worker-interval` | `1h`               | co ile Worker sprawdza płatności                                                     |

Dla resetu danych należy: zatrzymać serwer i usunąć `backend/data/data.json`.

## Testy

```bash
cd backend
go test ./...          # testy jednostkowe + integracyjny test całego przepływu HTTP
go vet ./...
```

## API (skrót)

- `POST /api/auth/register` - rejestracja nowego użytkownika
- `POST /api/auth/login` - logowanie użytkownika (zwraca token JWT)
- `POST /api/auth/logout` - wylogowanie użytkownika (unieważnia token JWT)
- `GET /api/me` - pobranie danych zalogowanego użytkownika
- `PUT /api/me/currency` - zmiana waluty użytkownika
- `GET /api/categories` - pobranie listy kategorii subskrypcji
- `GET|POST /api/subscriptions` - pobranie listy subskrypcji / dodanie nowej subskrypcji
- `GET|PUT|DELETE /api/subscriptions/{id}` - pobranie, modyfikacja lub usunięcie subskrypcji
- `POST /api/subscriptions/{id}/pause` - wstrzymanie subskrypcji
- `POST /api/subscriptions/{id}/resume` - wznowienie subskrypcji
- `GET /api/analytics/summary` - pobranie podsumowania analityki
- `GET /api/payments` - pobranie listy płatności
- `PUT /api/payments/{id}` - modyfikacja płatności
- `GET /api/payments/export.csv` - eksport płatności do CSV
- `POST /api/dev/worker/run?date=RRRR-MM-DD` - ręczne uruchomienie Workera (sprawdzenie płatności i wysyłka powiadomień)
- `GET /api/dev/outbox` - pobranie skrzynki e-mail (tylko w trybie deweloperskim)

## Diagramy

```bash
cd diagrams
python generate.py
```

> [!WARNING]
> Należy pobrać **plantuml.jar** ze strony https://plantuml.com/download oraz umieścić go w katalogu `diagrams/`

- [Diagram architektury systemu](diagrams/out/01_architektura.png) · [Źródło Graphviz](diagrams/01_architektura.dot)
- [Diagram klas domeny](diagrams/out/02_model_domenowy.png) · [Źródło PlantUML](diagrams/02_model_domenowy.puml)
- [Diagram warstwy logiki biznesowej](diagrams/out/03_warstwa_logiki.png) · [Źródło PlantUML](diagrams/03_warstwa_logiki.puml)
- [Diagram warstwy danych](diagrams/out/04_warstwa_danych.png) · [Źródło PlantUML](diagrams/04_warstwa_danych.puml)
- [Diagram warstwy prezentacji API](diagrams/out/05_warstwa_prezentacji_api.png) · [Źródło PlantUML](diagrams/05_warstwa_prezentacji_api.puml)
- [Diagram frontend SPA](diagrams/out/06_frontend_spa.png) · [Źródło PlantUML](diagrams/06_frontend_spa.puml)
