# System Monitorowania i Analizy Wydatków na Subskrypcje

Projekt zaliczeniowy z przedmiotu Inżynieria Oprogramowania (Politechnika Śląska, AEI, Semestr 5, 2026/2027).

Aplikacja webowa do monitorowania i analizy subskrypcji (np. Netflix, Spotify, chmura): pokazuje ile nas to kosztuje miesięcznie i rocznie, przypomina przed płatnością, trzyma historię płatności i podsumowania w jednej walucie. Subskrypcję można podzielić z innymi osobami (udziały w %), a administrator prowadzi katalog popularnych usług z cenami.

Podział na warstwy:

| Warstwa                         | Katalog                                                                                               |
| ------------------------------- | ----------------------------------------------------------------------------------------------------- |
| Prezentacji - klient (SPA)      | `frontend/src` - React 19 + TypeScript + Vite                                                         |
| Prezentacji - serwer (REST API) | `backend/internal/api`                                                                                |
| Logiki biznesowej               | `backend/internal/service`, `internal/domain`, `internal/security`                                    |
| Dostępu do danych i integracji  | `backend/internal/repository` (+ `sqldb`), `internal/currency`, `internal/pricing`, `internal/notify` |
| Composition Root (DI)           | `backend/cmd/server/main.go`                                                                          |

## Zespół

- Adrian Hevko - **lider zespołu**; frontend (cała aplikacja SPA); tablica projektu
- Kamil Hibszer - backend (serwer, model danych, baza SQLite, API, Worker, panel administratora)
- ~~Piotr Krzywoń - lider zespołu; frontend: lista i formularz subskrypcji, historia płatności; backend: historia płatności i eksport CSV~~ (zrezygnował)

## Technologie

- backend: Go, baza SQLite (sterownik `modernc.org/sqlite`, bez CGO); PostgreSQL planujemy w etapie 5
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

Otwórz http://localhost:5173 i zaloguj się kontem demo: **demo@example.com / Subskrypcje2026** (tworzone przy pierwszym starcie razem z kontami anna@example.com i bartek@example.com - to samo hasło, przydają się do testowania współdzielenia).

Konto administratora tworzy się przy starcie ze zmiennych środowiskowych:

```bash
ADMIN_EMAIL=admin@example.com ADMIN_PASSWORD='Jakies-haslo-2026' go run ./cmd/server
```

## Uruchomienie (tryb produkcyjny - jeden terminal)

```bash
cd frontend && npm install && npm run build && cd ..      # tworzy frontend/dist
cd backend && go run ./cmd/server                         # serwuje API i frontend: http://localhost:8080
```

## Flagi serwera

Każdą opcję można też podać zmienną środowiskową (w nawiasie).

| Flaga              | Domyślnie          | Opis                                                                                          |
| ------------------ | ------------------ | --------------------------------------------------------------------------------------------- |
| `-addr`            | `:8080`            | adres HTTP (`ADDR`)                                                                           |
| `-db`              | `sqlite`           | baza danych (`DB`) - na razie tylko SQLite                                                    |
| `-sqlite`          | `data/app.db`      | plik bazy SQLite (`SQLITE_PATH`)                                                              |
| `-static`          | `../frontend/dist` | katalog zbudowanego frontendu, pomijany jeśli nie istnieje                                    |
| `-dev-cors`        | (puste)            | adres frontendu z `npm run dev` dopuszczony przez CORS                                        |
| `-rates`           | `nbp`              | kursy walut: `nbp`, `simulator` albo `off` (`RATES_SOURCE`)                                   |
| `-seed-demo`       | `true`             | konta demo z przykładowymi danymi (`SEED_DEMO`)                                               |
| `-admin-email`     | (puste)            | e-mail konta administratora tworzonego przy starcie (`ADMIN_EMAIL`, hasło w `ADMIN_PASSWORD`) |
| `-secure-cookies`  | `false`            | ciasteczko sesji tylko przez HTTPS (`SECURE_COOKIES`)                                         |
| `-trust-proxy`     | `false`            | serwer za reverse proxy - adres klienta z `X-Forwarded-For` (`TRUST_PROXY`)                   |
| `-pricing-url`     | (puste)            | adres Pricing API z cenami referencyjnymi (`PRICING_API_URL`, klucz w `PRICING_API_KEY`)      |
| `-worker-interval` | `1h`               | co ile Worker sprawdza płatności                                                              |

Reset danych: zatrzymać serwer i usunąć plik `backend/data/app.db`.

## Testy

```bash
cd backend
go test ./...          # testy jednostkowe + testy całego przepływu HTTP (na SQLite w katalogu tymczasowym)
go vet ./...
```

## API (skrót)

- `POST /api/auth/register`, `POST /api/auth/login`, `POST /api/auth/logout` - konto i logowanie (sesja w ciasteczku)
- `GET /api/me`, `PUT /api/me/settings`, `PUT /api/me/password` - dane i ustawienia zalogowanego użytkownika
- `GET|POST /api/subscriptions` - lista / dodanie subskrypcji
- `GET|PUT|DELETE /api/subscriptions/{id}` - szczegóły, edycja (także podział kosztów), usunięcie
- `POST /api/subscriptions/preview` - podgląd zaległych płatności przed zapisem
- `POST /api/subscriptions/{id}/pause`, `POST /api/subscriptions/{id}/resume` - wstrzymanie i wznowienie
- `POST /api/subscriptions/{id}/respond` - odpowiedź na zaproszenie do subskrypcji współdzielonej
- `GET|POST /api/categories`, `PUT|DELETE /api/categories/{id}` - kategorie (systemowe + własne użytkownika)
- `GET|POST /api/plan-types`, `PUT|DELETE /api/plan-types/{id}` - własne typy subskrypcji (np. Premium)
- `GET /api/catalog` - katalog usług do formularza
- `GET /api/analytics/summary`, `GET /api/analytics/report`, `GET /api/analytics/calendar` - podsumowania i raporty
- `GET /api/payments`, `PUT|DELETE /api/payments/{id}`, `GET /api/payments/export.csv` - historia płatności
- `GET /api/notifications`, `POST /api/notifications/{id}/read` - powiadomienia w aplikacji
- `GET|POST /api/support/tickets` - zgłoszenia do pomocy
- `/api/admin/...` - panel administratora (konta, zgłoszenia, kategorie, katalog i ceny referencyjne, waluty, dziennik, symulator e-mail)

## Diagramy

```bash
cd diagrams
python generate.py
```

> [!WARNING]
> Należy pobrać **plantuml.jar** ze strony https://plantuml.com/download oraz umieścić go w katalogu `diagrams/`

Etap 3 - struktura:

- [Diagram architektury systemu](diagrams/out/01_architektura.png) · [Źródło Graphviz](diagrams/01_architektura.dot)
- [Diagram klas domeny](diagrams/out/02_model_domenowy.png) · [Źródło PlantUML](diagrams/02_model_domenowy.puml)
- [Diagram warstwy logiki biznesowej](diagrams/out/03_warstwa_logiki.png) · [Źródło PlantUML](diagrams/03_warstwa_logiki.puml)
- [Diagram warstwy danych](diagrams/out/04_warstwa_danych.png) · [Źródło PlantUML](diagrams/04_warstwa_danych.puml)
- [Diagram warstwy prezentacji API](diagrams/out/05_warstwa_prezentacji_api.png) · [Źródło PlantUML](diagrams/05_warstwa_prezentacji_api.puml)
- [Diagram frontend SPA](diagrams/out/06_frontend_spa.png) · [Źródło PlantUML](diagrams/06_frontend_spa.puml)

Etap 4 - diagramy sekwencji:

- [Dodaj subskrypcję](diagrams/out/07_sekwencja_dodaj_subskrypcje.png) · [Źródło PlantUML](diagrams/07_sekwencja_dodaj_subskrypcje.puml)
- [Współdzielenie subskrypcji](diagrams/out/08_sekwencja_wspoldzielenie.png) · [Źródło PlantUML](diagrams/08_sekwencja_wspoldzielenie.puml)
- [Katalog i ceny referencyjne](diagrams/out/09_sekwencja_katalog_ceny.png) · [Źródło PlantUML](diagrams/09_sekwencja_katalog_ceny.puml)
