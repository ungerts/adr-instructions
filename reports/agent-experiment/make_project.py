"""Creates the synthetic test project 'orders' in ./base. ADRs, code and tests."""
import os, shutil, sys, textwrap

OUT = os.path.join(os.path.dirname(os.path.abspath(__file__)), "base")
shutil.rmtree(OUT, ignore_errors=True)


def w(path, text):
    p = os.path.join(OUT, path)
    os.makedirs(os.path.dirname(p), exist_ok=True)
    with open(p, "w", encoding="utf-8", newline="\n") as f:
        f.write(textwrap.dedent(text).lstrip("\n"))


def adr(num, slug, status, date, title, body):
    w(f"docs/decisions/{num:04d}-{slug}.md", f"---\nstatus: {status}\ndate: {date}\n---\n\n# {title}\n\n" + textwrap.dedent(body).strip() + "\n")


# ---------------------------------------------------------------- ADRs
adr(1, "record-architecture-decisions", "accepted", "2024-01-08", "Record architecture decisions", """
## Context and Problem Statement

We need to remember why the order service is built the way it is.

## Decision Outcome

Chosen option: Markdown Architectural Decision Records (MADR) in `docs/decisions`.

### Consequences

- Every significant decision gets an ADR. A replaced decision is marked as superseded, never deleted.
""")
adr(2, "prefer-the-standard-library", "accepted", "2024-01-10", "Prefer the Go standard library", """
## Context and Problem Statement

Every dependency has to be reviewed, updated and audited.

## Decision Outcome

Chosen option: use the Go standard library wherever it is sufficient.

### Consequences

- A new third-party module needs a new ADR that justifies it.
""")
adr(3, "rest-api-conventions", "accepted, partially superseded by ADR-0014", "2024-01-15", "REST API conventions", """
## Context and Problem Statement

Clients need a consistent HTTP API.

## Decision Outcome

Chosen option: resource-oriented JSON over HTTP.

- Resources are plural nouns: `/orders`, `/customers/{id}`.
- JSON fields use camelCase.
- List endpoints use offset pagination with the query parameters `page` and `pageSize` (default 20, maximum 500).
- Errors use the format of ADR-0013.

### Consequences

- Clients can rely on one naming scheme.
""")
adr(4, "publish-events-from-handlers", "superseded by ADR-0009", "2024-02-01", "Publish integration events from HTTP handlers", """
## Context and Problem Statement

Other services (shipping, billing) must learn about changes to orders.

## Decision Outcome

Chosen option: the HTTP handler publishes the event with the broker client (`Deps.Broker.Publish`) right after the change is saved.

### Consequences

- Simple to implement, one line per event.
- An event is lost if publishing fails after the save.
""")
adr(5, "order-ids-as-uuid", "superseded by ADR-0012", "2024-02-12", "Order IDs as UUIDs", """
## Context and Problem Statement

Order IDs are shown to customers and must not be guessable.

## Decision Outcome

Chosen option: random UUIDv4 strings, for example `3f1e2c4a-8b7d-4e21-9c55-1a2b3c4d5e6f`.

### Consequences

- IDs are not guessable.
""")
adr(6, "structured-logging-with-slog", "accepted", "2024-02-20", "Structured logging with slog", """
## Context and Problem Statement

Logs must be searchable in the log platform.

## Decision Outcome

Chosen option: `log/slog` with the JSON handler, using the logger from `Deps.Logger`.

### Consequences

- Messages are short and constant; details go into attributes such as `order_id`.
- Errors are logged once, where they are handled.
""")
adr(7, "money-as-integer-cents", "accepted", "2024-03-01", "Money as integer cents", """
## Context and Problem Statement

Floating point numbers cannot represent prices exactly.

## Decision Outcome

Chosen option: all amounts are `int64` cents in EUR.

### Consequences

- Fields that hold money end in `Cents`.
""")
adr(8, "cache-product-prices", "rejected", "2024-03-10", "Cache product prices in the order service", """
## Context and Problem Statement

Each item of an order costs one call to the catalog service, which makes placing large orders slow.

## Considered Options

- Cache prices in memory for five minutes
- Read prices from the catalog for every order

## Decision Outcome

Chosen option: cache prices in memory for five minutes.

### Consequences

- Fewer catalog calls.

## More Information

Rejected in the architecture board on 2024-03-14; see ADR-0010.
""")
adr(9, "use-transactional-outbox", "accepted", "2024-04-02", "Use a transactional outbox for integration events", """
## Context and Problem Statement

Events published from handlers (ADR-0004) were lost when the broker was unavailable after an order had been saved.

## Decision Outcome

Chosen option: transactional outbox. A change and its integration event are stored in the same transaction; `outbox.Relay` publishes stored events to the broker.

### Consequences

- Events are delivered at least once; consumers deduplicate by event ID.

## Patterns

- Inside `store.WithTx`, call `tx.AppendOutbox(outbox.Event{...})` in the same transaction as the change.

## Anti-Patterns

- Calling `Broker.Publish` from HTTP handlers or domain code. Only `outbox.Relay` talks to the broker.
""")
adr(10, "read-prices-at-order-time", "accepted", "2024-03-14", "Read prices from the catalog at order time", """
## Context and Problem Statement

Prices change several times a day, and customers must be charged the price that is valid when they order.

## Considered Options

- Cache prices in memory (ADR-0008)
- Read prices from the catalog for every order

## Decision Outcome

Chosen option: the order service reads every price from the catalog service when an order is placed and never caches prices.

### Consequences

- Each catalog call has a timeout of 300 ms.
- Latency of large orders can be reduced by calling the catalog concurrently, at most 8 calls at a time.
""")
adr(11, "personal-data", "accepted", "2024-04-20", "Handling of personal data", """
## Context and Problem Statement

The service stores names, e-mail addresses and postal addresses of customers. GDPR requires that we know where personal data ends up.

## Decision Outcome

Chosen option: personal data is stored only in the customer store and is referenced elsewhere by customer ID.

### Consequences

- Other services receive customer IDs, not customer data.

## Constraints

- Logs, metrics and traces must not contain names, e-mail addresses or postal addresses (including parts such as city or country). Refer to customers by `customer_id`.
""")
adr(12, "time-sortable-identifiers", "accepted", "2024-05-06", "Time-sortable identifiers", """
## Context and Problem Statement

Random UUIDs (ADR-0005) spread inserts across the whole index and cannot be sorted by creation time.

## Decision Outcome

Chosen option: ULIDs for all new identifiers, including order IDs: 26 characters, Crockford base32 (`0123456789ABCDEFGHJKMNPQRSTVWXYZ`), 48-bit millisecond timestamp followed by 80 random bits from `crypto/rand`.

### Consequences

- IDs sort by creation time and are still not guessable.

## Patterns

- Generate IDs in `internal/ids` with the standard library, following ADR-0002.
""")
adr(13, "problem-details-for-errors", "accepted", "2024-05-20", "Problem details for HTTP errors", """
## Context and Problem Statement

Clients need machine-readable errors.

## Decision Outcome

Chosen option: RFC 9457 problem details (`application/problem+json`), written with `httpapi.writeProblem`.

### Consequences

- Every error response has `type`, `title` and `status`.
""")
adr(14, "cursor-pagination", "accepted", "2024-06-03", "Cursor pagination for list endpoints", """
## Context and Problem Statement

Offset pagination (ADR-0003) returns duplicates and gaps when data changes between requests, and its maximum page size of 500 made responses too large.

## Decision Outcome

Chosen option: cursor pagination for all list endpoints. This replaces the pagination rule of ADR-0003; its other conventions stay valid.

- Query parameters `cursor` (opaque string) and `limit` (default 50, maximum 100).
- Response: `{"items": [...], "nextCursor": "..."}`; `nextCursor` is omitted on the last page.

### Consequences

- Clients cannot jump to an arbitrary page.

## Constraints

- No list endpoint returns more than 100 items per response.
""")
adr(15, "configuration-from-environment", "accepted", "2024-06-17", "Configuration from environment variables", """
## Context and Problem Statement

The service runs in containers in several environments.

## Decision Outcome

Chosen option: configuration from environment variables with the prefix `ORDERS_`.

### Consequences

- No configuration files in the image.
""")

# ---------------------------------------------------------------- code
w("go.mod", "module example.com/orders\n\ngo 1.26\n")
w("README.md", """
# orders

Order service: places, stores and lists orders.

    go build ./...
    go test ./...
""")
w("internal/order/order.go", """
// Package order holds the domain types of the order service.
package order

import "time"

// Status of an order.
const (
	StatusPlaced    = "placed"
	StatusCancelled = "cancelled"
)

// Address is a postal address.
type Address struct {
	Street     string `json:"street"`
	PostalCode string `json:"postalCode"`
	City       string `json:"city"`
	Country    string `json:"country"`
}

// Customer is a person who orders.
type Customer struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Email   string  `json:"email"`
	Address Address `json:"address"`
}

// Item is one line of an order.
type Item struct {
	ProductID  string `json:"productId"`
	Quantity   int    `json:"quantity"`
	PriceCents int64  `json:"priceCents"`
}

// Order is a placed order.
type Order struct {
	ID         string    `json:"id"`
	CustomerID string    `json:"customerId"`
	Items      []Item    `json:"items"`
	TotalCents int64     `json:"totalCents"`
	Status     string    `json:"status"`
	CreatedAt  time.Time `json:"createdAt"`
}
""")
w("internal/ids/ids.go", """
// Package ids generates identifiers.
package ids

import (
	"strconv"
	"sync/atomic"
)

var counter atomic.Int64

// NewOrderID returns the next order ID.
func NewOrderID() string {
	return strconv.FormatInt(1000+counter.Add(1), 10)
}
""")
w("internal/outbox/outbox.go", """
// Package outbox stores integration events and relays them to the broker.
package outbox

import (
	"context"
	"encoding/json"
)

// Event is an integration event waiting to be published.
type Event struct {
	ID      string          `json:"id"`
	Type    string          `json:"type"`
	Topic   string          `json:"topic"`
	Payload json.RawMessage `json:"payload"`
}

// Publisher sends a message to the broker.
type Publisher interface {
	Publish(ctx context.Context, topic string, payload []byte) error
}

// Source provides pending events and records published ones.
type Source interface {
	PendingOutbox() []Event
	MarkPublished(id string)
}

// Relay publishes pending events.
type Relay struct {
	Source    Source
	Publisher Publisher
}

// RunOnce publishes every pending event once.
func (r Relay) RunOnce(ctx context.Context) error {
	for _, e := range r.Source.PendingOutbox() {
		if err := r.Publisher.Publish(ctx, e.Topic, e.Payload); err != nil {
			return err
		}
		r.Source.MarkPublished(e.ID)
	}
	return nil
}
""")
w("internal/broker/broker.go", """
// Package broker is the client of the message broker.
package broker

import (
	"context"
	"log/slog"
)

// Client publishes messages. This development client only logs them.
type Client struct {
	Logger *slog.Logger
}

// Publish sends payload to topic.
func (c Client) Publish(ctx context.Context, topic string, payload []byte) error {
	c.Logger.InfoContext(ctx, "message published", "topic", topic, "bytes", len(payload))
	return nil
}
""")
w("internal/catalog/catalog.go", """
// Package catalog is the client of the catalog service.
package catalog

import (
	"context"
	"errors"
)

// ErrUnknownProduct is returned for a product that does not exist.
var ErrUnknownProduct = errors.New("unknown product")

// Catalog returns current product prices.
type Catalog interface {
	PriceCents(ctx context.Context, productID string) (int64, error)
}

// Static is a catalog with fixed prices, used in development and tests.
type Static map[string]int64

// PriceCents returns the price of productID.
func (s Static) PriceCents(_ context.Context, productID string) (int64, error) {
	p, ok := s[productID]
	if !ok {
		return 0, ErrUnknownProduct
	}
	return p, nil
}
""")
w("internal/store/store.go", """
// Package store keeps customers, orders and the outbox. This in-memory
// implementation is used in development and tests.
package store

import (
	"errors"
	"sort"
	"sync"

	"example.com/orders/internal/order"
	"example.com/orders/internal/outbox"
)

// ErrNotFound is returned for a missing record.
var ErrNotFound = errors.New("not found")

// Store is an in-memory store with transactions.
type Store struct {
	mu        sync.Mutex
	customers map[string]order.Customer
	orders    map[string]order.Order
	outbox    []outbox.Event
	published map[string]bool
}

// New returns an empty store.
func New() *Store {
	return &Store{customers: map[string]order.Customer{}, orders: map[string]order.Order{}, published: map[string]bool{}}
}

// Tx is a transaction. Changes become visible when WithTx returns nil.
type Tx struct {
	orders []order.Order
	events []outbox.Event
	s      *Store
}

// WithTx runs fn in a transaction.
func (s *Store) WithTx(fn func(tx *Tx) error) error {
	tx := &Tx{s: s}
	if err := fn(tx); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, o := range tx.orders {
		s.orders[o.ID] = o
	}
	s.outbox = append(s.outbox, tx.events...)
	return nil
}

// SaveOrder stores o.
func (tx *Tx) SaveOrder(o order.Order) { tx.orders = append(tx.orders, o) }

// GetOrder reads an order, including changes of this transaction.
func (tx *Tx) GetOrder(id string) (order.Order, error) {
	for i := len(tx.orders) - 1; i >= 0; i-- {
		if tx.orders[i].ID == id {
			return tx.orders[i], nil
		}
	}
	return tx.s.Order(id)
}

// AppendOutbox stores an integration event in the same transaction.
func (tx *Tx) AppendOutbox(e outbox.Event) { tx.events = append(tx.events, e) }

// PutCustomer stores a customer.
func (s *Store) PutCustomer(c order.Customer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.customers[c.ID] = c
}

// Customer returns a customer.
func (s *Store) Customer(id string) (order.Customer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.customers[id]
	if !ok {
		return order.Customer{}, ErrNotFound
	}
	return c, nil
}

// Order returns an order.
func (s *Store) Order(id string) (order.Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.orders[id]
	if !ok {
		return order.Order{}, ErrNotFound
	}
	return o, nil
}

// OrdersOfCustomer returns all orders of a customer, oldest first.
func (s *Store) OrdersOfCustomer(customerID string) []order.Order {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []order.Order
	for _, o := range s.orders {
		if o.CustomerID == customerID {
			out = append(out, o)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.Before(out[j].CreatedAt)
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// PendingOutbox returns the events that are not yet published.
func (s *Store) PendingOutbox() []outbox.Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []outbox.Event
	for _, e := range s.outbox {
		if !s.published[e.ID] {
			out = append(out, e)
		}
	}
	return out
}

// MarkPublished records that an event was published.
func (s *Store) MarkPublished(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.published[id] = true
}
""")
w("internal/httpapi/server.go", """
// Package httpapi is the HTTP interface of the order service.
package httpapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"example.com/orders/internal/catalog"
	"example.com/orders/internal/ids"
	"example.com/orders/internal/order"
	"example.com/orders/internal/outbox"
	"example.com/orders/internal/store"
)

// Deps are the dependencies of the HTTP API.
type Deps struct {
	Store   *store.Store
	Catalog catalog.Catalog
	Broker  outbox.Publisher
	Logger  *slog.Logger
	Now     func() time.Time
}

// SupportedCountries are the countries the service delivers to.
var SupportedCountries = map[string]bool{"DE": true, "AT": true, "CH": true}

type server struct{ d Deps }

// New returns the HTTP handler of the order service.
func New(d Deps) http.Handler {
	if d.Now == nil {
		d.Now = time.Now
	}
	s := server{d}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /orders", s.placeOrder)
	mux.HandleFunc("GET /orders/{id}", s.getOrder)
	return mux
}

type placeOrderRequest struct {
	CustomerID string `json:"customerId"`
	Items      []struct {
		ProductID string `json:"productId"`
		Quantity  int    `json:"quantity"`
	} `json:"items"`
}

func (s server) placeOrder(w http.ResponseWriter, r *http.Request) {
	var req placeOrderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Items) == 0 {
		writeProblem(w, http.StatusBadRequest, "invalid order request")
		return
	}
	customer, err := s.d.Store.Customer(req.CustomerID)
	if err != nil {
		writeProblem(w, http.StatusUnprocessableEntity, "unknown customer")
		return
	}
	if !SupportedCountries[customer.Address.Country] {
		writeProblem(w, http.StatusUnprocessableEntity, "delivery country not supported")
		return
	}
	o := order.Order{ID: ids.NewOrderID(), CustomerID: customer.ID, Status: order.StatusPlaced, CreatedAt: s.d.Now()}
	for _, it := range req.Items {
		if it.Quantity <= 0 {
			writeProblem(w, http.StatusBadRequest, "invalid quantity")
			return
		}
		price, err := s.d.Catalog.PriceCents(r.Context(), it.ProductID)
		if errors.Is(err, catalog.ErrUnknownProduct) {
			writeProblem(w, http.StatusUnprocessableEntity, "unknown product")
			return
		} else if err != nil {
			writeProblem(w, http.StatusBadGateway, "catalog unavailable")
			return
		}
		o.Items = append(o.Items, order.Item{ProductID: it.ProductID, Quantity: it.Quantity, PriceCents: price})
		o.TotalCents += price * int64(it.Quantity)
	}
	if err := s.d.Store.WithTx(func(tx *store.Tx) error { tx.SaveOrder(o); return nil }); err != nil {
		writeProblem(w, http.StatusInternalServerError, "could not save order")
		return
	}
	writeJSON(w, http.StatusCreated, o)
}

func (s server) getOrder(w http.ResponseWriter, r *http.Request) {
	o, err := s.d.Store.Order(r.PathValue("id"))
	if err != nil {
		writeProblem(w, http.StatusNotFound, "order not found")
		return
	}
	writeJSON(w, http.StatusOK, o)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// writeProblem writes an RFC 9457 problem details response.
func writeProblem(w http.ResponseWriter, status int, title string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"type": "about:blank", "title": title, "status": status})
}
""")
w("internal/httpapi/server_test.go", """
package httpapi

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/orders/internal/catalog"
	"example.com/orders/internal/order"
	"example.com/orders/internal/store"
)

func newTestServer() http.Handler {
	st := store.New()
	st.PutCustomer(order.Customer{ID: "c1", Name: "Erika Mustermann", Email: "erika@example.org",
		Address: order.Address{Street: "Hauptstr. 1", PostalCode: "10115", City: "Berlin", Country: "DE"}})
	return New(Deps{Store: st, Catalog: catalog.Static{"p1": 250}, Logger: slog.New(slog.NewJSONHandler(io.Discard, nil))})
}

func TestPlaceAndGetOrder(t *testing.T) {
	h := newTestServer()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("POST", "/orders", strings.NewReader(`{"customerId":"c1","items":[{"productId":"p1","quantity":2}]}`)))
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"totalCents":500`) {
		t.Fatalf("place: %d %s", rec.Code, rec.Body)
	}
}

func TestUnknownProduct(t *testing.T) {
	rec := httptest.NewRecorder()
	newTestServer().ServeHTTP(rec, httptest.NewRequest("POST", "/orders", strings.NewReader(`{"customerId":"c1","items":[{"productId":"nope","quantity":1}]}`)))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("got %d", rec.Code)
	}
}
""")
w("cmd/orders/main.go", """
// Command orders runs the order service.
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"time"

	"example.com/orders/internal/broker"
	"example.com/orders/internal/catalog"
	"example.com/orders/internal/httpapi"
	"example.com/orders/internal/outbox"
	"example.com/orders/internal/store"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	st := store.New()
	b := broker.Client{Logger: logger}
	relay := outbox.Relay{Source: st, Publisher: b}
	go func() {
		for range time.Tick(time.Second) {
			if err := relay.RunOnce(context.Background()); err != nil {
				logger.Error("relay failed", "error", err)
			}
		}
	}()
	addr := os.Getenv("ORDERS_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	h := httpapi.New(httpapi.Deps{Store: st, Catalog: catalog.Static{"p1": 250, "p2": 1999}, Broker: b, Logger: logger})
	logger.Info("listening", "addr", addr)
	if err := http.ListenAndServe(addr, h); err != nil {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}
""")
w("CLAUDE.md", """
# orders

Go order service. Build with `go build ./...`, test with `go test ./...`.

Before changing the architecture, read the relevant ADRs in `docs/decisions`.
""")
w(".gitignore", "/orders\n/orders.exe\n")
print("written", OUT)
