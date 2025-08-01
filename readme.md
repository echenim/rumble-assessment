# Rumble Advertising Center Golang Challenge

This challenge is running in a simulated environment and is using a simple one file approach to understand how you think about and solve problems. The boundaries are that the results need to be accessible via curl, the code needs to compile and run within this environment, and the instructions to get the results should be clear. 

## Objectives

This challenge has two components: written and code. For the written, create a well formatted markdown document outlining your responses. Point form and succinct responses are valued.

### Written
- Review the existing code, what is the work that needs to be done if you were to take this code into production in your opinion? How does this mock up / challenge exercise differ from what you would expect to see in the 'real world'? 
- Also use this document to highlight what you have done in the code (and why)

## Code
Please complete the following (based on and using the code provided)
- Right now the project uses mock data, please externalize this so that the program can injest both a JSON file and an external url as a source of mock transactions
- Add a command line option to be able to specify the data source file name, e.g: 
```
# json file
./main --transactions transactions.json

# external url
./main --transactions https://domain.com/transactions.json
```
- Instead of displaying the PAN with GetTransactions it is preferred to only display the last four digits and replace the rest of the PAN with `*`; create a function to achieve this and ensure that all output is handled in this way
- Create an endpoint that returns the transactions ordered by descending posted_timestamp 
- Create a test for GetTransactions and your new functions





# My Take & Review 4 Production Readiness

Alright — I’ve gone through the code.  
It works. But if we’re talking about shipping this into a real production environment, there are a few things we should tweak, tighten, and probably rethink.  

Let’s walk through it like I would  at work.

## 1. First Impressions – Code Quality & Structure

Right now, we’ve got:

- Everything in one file (`main.go`).
- Mock data hardcoded right there in the same file.
- No clear separation between routing, business logic, and data.

### What I’d do

Split it up:

```bash
cmd/server/main.go        # Starts the server
internal/handlers/        # HTTP handlers
internal/services/        # Business logic
internal/storage/         # Where the mock data or DB calls live
```

- Keep main.go boring. It should just wire things together.

- Keep each package focused — if I need to fix transaction formatting, I shouldn’t have to read HTTP routing code.

---

### 2. Logging & Error Handling

Right now, the error handling is:

```go
if err != nil {
    w.WriteHeader(http.StatusInternalServerError)
    return
}
```

That tells the client something went wrong, but gives us zero visibility into what went wrong. In production, that’s a nightmare. Also, we’re using fmt.Fprint without any real logging.

### What I’d do

- Use a structured logger like zap or zerolog.

- Always log with context — e.g., request path, method, request ID.

- Wrap errors so we know where they came from:

```go
if err != nil {
    logger.Error("failed to encode JSON", zap.Error(err))
    http.Error(w, "Internal Server Error", http.StatusInternalServerError)
    return
}
```

That way, if this blows up at 2 AM, I can actually debug it without playing “guess the bug.”

---

### 3. Security – This is a Big One

We’re returning raw PAN numbers (full credit card numbers).  
This is a PCI DSS violation and an instant “do not pass go” in production.

If a bank or payment processor saw this, they’d shut down the API before you could blink.

#### What I’d do

- Mask the PAN** — show only last 4 digits:

```go
func MaskPAN(pan string) string {
 if len(pan) <= 4 {
  return pan
 }
 return strings.Repeat("*", len(pan)-4) + pan[len(pan)-4:]
}
```

- Or better yet, don’t return PAN at all unless there’s a business need.

- Never log PAN — ever.

---

### 4. Testing – We Have None

We’ve got no unit tests, no integration tests… nothing.  
That’s like deploying a plane with no test flights.

Even for a small service like this, we should:

- Test the handler to make sure it returns 200 and the right JSON.
- Test the masking logic for PANs.
- Test error paths.

### Example

```go
func TestGetTransactions(t *testing.T) {
    req := httptest.NewRequest(http.MethodGet, "/transactions", nil)
    w := httptest.NewRecorder()

    GetTransactions(w, req)

    if w.Code != http.StatusOK {
        t.Errorf("expected 200, got %d", w.Code)
    }
}
```

---

### 5. Performance – Right Now, It’s Fine

We’re serving static mock data, so performance isn’t a concern yet.
But if we start pulling from a database or serving 10K+ requests/sec:

- Pre-marshal static data into JSON and serve from memory.
- Consider caching for real queries.

---

### 6. CI/CD – We Need It

Right now, deployment would be “copy-paste and pray.”
That’s not a strategy.

In production:

- CI should run go fmt, go vet, staticcheck, and all tests.
- Build a Docker image.
- Deploy with version tags.
- Use a blue-green or canary release process.

---

### 7. Monitoring & Observability

Today, we have no metrics, no tracing, no logs.
When something goes wrong, we’d be flying blind.

In production:

- Add Prometheus metrics (request_count, request_latency).
- Add tracing with OpenTelemetry so we can follow a request through the system.
- Aggregate logs into ELK, Datadog, or similar.

---

### 8. Scalability & Resilience

We’re running on http.ListenAndServe(":8000", nil) — no graceful shutdown.

In production:

- Run in a stateless way so we can scale horizontally.
- Use context for request timeouts and graceful shutdown.
- Add retry/backoff for any external calls.

Example:

```go
srv := &http.Server{Addr: ":8000", Handler: mux}

go func() {
    if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
        log.Fatalf("server error: %v", err)
    }
}()

<-ctx.Done()
srv.Shutdown(ctx)

```

---

### Final Note, if We Were Shipping This

1. Refactor into a clean, modular Go project.
2. Mask or remove PAN from API output.
3. Add structured logging and proper error wrapping.
4. Write basic unit + integration tests.
5. Set up CI/CD to lint, test, and build automatically.
6. Add monitoring and tracing.
7. Deploy behind HTTPS with a reverse proxy or TLS-enabled Go server.
