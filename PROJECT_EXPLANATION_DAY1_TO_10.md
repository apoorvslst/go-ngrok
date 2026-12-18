# 🚀 Tunnel (Go-Ngrok): Complete Day 0 to Day 10 Architecture & Learning Guide

Welcome to the comprehensive master guide for **Tunnel**, an ngrok-style reverse tunneling system built from scratch in Go.

> 📱 **Phone-Readable Edition**: Every diagram in this document is specifically crafted with a **strict vertical layout (under 42 characters wide)**. All ASCII borders use aligned box-drawing characters (`┌─┐`, `│`, `└─┘`, `▼`) so you can read this comfortably on a smartphone or export it to PDF without broken lines or horizontal scrolling!

---

## 📑 Table of Contents

- [Day 0: Project Overview, What is a Reverse Tunnel & Go Basics](#-day-0-project-overview-what-is-a-reverse-tunnel--go-basics)
  - [1. 🌍 The Project Explained for Absolute Beginners](#1--the-project-explained-for-absolute-beginners)
  - [2. 📊 Diagram: The Localhost Dilemma & Reverse Tunnel Solution](#2--diagram-the-localhost-dilemma--reverse-tunnel-solution)
  - [3. 📁 Project Folder Structure (With Node.js Equivalents)](#3--project-folder-structure-with-nodejs-equivalents)
  - [4. 🔄 Basic Program Flow: How Everything Connects](#4--basic-program-flow-how-everything-connects)
  - [5. 💡 Common Go Idioms for Node.js Developers](#5--common-go-idioms-for-nodejs-developers)
- **PART 1: DAYS 1 TO 5 (SERVER & CLIENT FOUNDATIONS)**
  - [Day 1: TCP Foundations & Raw Connection Pipes (Server & Client)](#-day-1-tcp-foundations--raw-connection-pipes-server--client)
  - [Day 2: Protocol Framing & Handshake Authentication (Server & Client)](#-day-2-protocol-framing--handshake-authentication-server--client)
  - [Day 3: Connection Multiplexing with Yamux (Server & Client)](#-day-3-connection-multiplexing-with-yamux-server--client)
  - [Day 4: In-Memory Registry & Subdomain Routing (Server & Client)](#-day-4-in-memory-registry--subdomain-routing-server--client)
  - [Day 5: End-to-End Reverse Proxying & Local Forwarder (Server & Client)](#-day-5-end-to-end-reverse-proxying--local-forwarder-server--client)
- **PART 2: DAYS 6 TO 10 (SERVER & CLIENT PRODUCTION HARDENING)**
  - [Day 6: Server Grace Period & Client Auto-Reconnect (Server & Client)](#-day-6-server-grace-period--client-auto-reconnect-server--client)
  - [Day 7: Live Traffic Inspector & Webhook Replay (Server & Client)](#-day-7-live-traffic-inspector--webhook-replay-server--client)
  - [Day 8: Abuse Controls — Semaphores & Panic Recovery (Server & Client)](#-day-8-abuse-controls--semaphores--panic-recovery-server--client)
  - [Day 9: Production Observability & Live Telemetry (Server & Client)](#-day-9-production-observability--live-telemetry-server--client)
  - [Day 10: Graceful Shutdown & Zero-Downtime Drain (Server & Client)](#-day-10-graceful-shutdown--zero-downtime-drain-server--client)
- [🏆 Grand Master Map: End-to-End Request Journey](#-grand-master-map-end-to-end-request-journey)

---

# 🔰 DAY 0: PROJECT OVERVIEW, WHAT IS A REVERSE TUNNEL & GO BASICS

---

## 📅 Day 0: Project Overview, What is a Reverse Tunnel & Go Basics

### 1. 🌍 The Project Explained for Absolute Beginners

#### How to explain this project to anyone (even non-technical people):

Imagine you are building a website or app on your laptop. You open your browser and type `http://localhost:3000`. You can see your app working perfectly.

Now, imagine three real situations:
1. **Show a client or friend**: You want to show your app to a friend in another city or a client on Zoom. How do they open it? If you send them `http://localhost:3000`, it tries to open *their own* computer, not yours!
2. **Test payment webhooks (Stripe / Razorpay)**: When a customer buys something, Stripe needs to send a notification (HTTP POST webhook) to your code. But Stripe is out on the public internet — it has no way to find your laptop sitting in your bedroom!
3. **Test mobile apps on a real phone**: You have an app on your physical phone, but the backend is running on your laptop.

#### The Problem: The "Firewall & NAT" Wall
Your laptop is connected to your home Wi-Fi router. Your router assigns your laptop a private IP address (like `192.168.1.15`). 
Your home router has a **Firewall & NAT (Network Address Translation)**:
- It lets you reach OUT to the world (you can visit Google, YouTube).
- But it **strictly blocks any incoming connection** from the outside world! If someone on the internet tries to connect to your laptop, your router immediately drops the packet.

#### The Solution: The Reverse Tunnel Secret
How does **Tunnel (our Go-Ngrok clone)** solve this?

Instead of waiting for someone to connect **inward** to your laptop (which is blocked):
1. **Outbound Call**: Your laptop runs a small program (the **Tunnel Client**) that makes an **outbound** call to a public cloud server that we own (the **Tunnel Server** on port `:9000`). Because this call is outbound, your home router lets it pass with zero friction!
2. **Keep the Pipe Open**: The client and server keep this connection alive 24/7 like an open telephone call.
3. **Public Gateway**: The server assigns you a public URL (like `https://rahul.tunnel.dev:8080`).
4. **Traffic Forwarding**: When anyone on the internet (a client, or Stripe's payment webhook) visits `https://rahul.tunnel.dev:8080`, our server catches the request and shoots it **down the existing open pipe** directly into your laptop's `localhost:3000`!
5. **Response**: Your laptop processes the request, sends the response back up the pipe to the server, and the server displays it to the visitor.

**To the visitor, it looks like your app is hosted in a high-end cloud datacenter!**

#### Why build it ourselves from scratch in Go?
Commercial tools like ngrok are closed-source, charge monthly subscriptions for static subdomains, and limit bandwidth. By building Tunnel in Go, we master the hardest engineering problems in backend and systems design:
- Raw TCP socket programming (`net.Conn`, `net.Listener`)
- Custom binary message framing and handshakes
- Stream multiplexing over a single connection (`yamux`)
- Hijacking Go's reverse proxy transport (`DialContext`)
- State machines with grace-period reconnection
- Lock-free high-speed CPU atomic telemetry (`sync/atomic`)
- Production abuse controls (semaphores, panic recovery, connection draining)

---

### 2. 📊 Diagram: The Localhost Dilemma & Reverse Tunnel Solution

```text
┌──────────────────────────────────────┐
│ THE PROBLEM: HOME WI-FI / NAT WALL   │
│                                      │
│  [ Outside Internet / Stripe ]       │
│                │                     │
│                ▼                     │
│        [ Home Wi-Fi Router ]         │
│          NAT / FIREWALL              │
│                X  (BLOCKED!)         │
│                ▼                     │
│        [ Your Laptop: :3000 ]        │
└──────────────────────────────────────┘
                   │
                   ▼ (The Tunnel Fix!)
┌──────────────────────────────────────┐
│ STEP 1: CLIENT CALLS OUTBOUND        │
│ Rahul's laptop dials OUT to server:  │
│ net.Dial("tcp", "server:9000")       │
│ Outbound traffic is ALLOWED!         │
└──────────────────┬───────────────────┘
                   │
                   ▼
┌──────────────────────────────────────┐
│ STEP 2: PERSISTENT PIPE KEPT ALIVE   │
│ Single TCP pipe stays open 24/7.     │
│ Server reserves: rahul.tunnel.dev    │
└──────────────────┬───────────────────┘
                   │
                   ▼
┌──────────────────────────────────────┐
│ STEP 3: VISITOR HITS CLOUD GATEWAY   │
│ Visitor / Stripe calls:              │
│ GET https://rahul.tunnel.dev:8080    │
└──────────────────┬───────────────────┘
                   │
                   ▼
┌──────────────────────────────────────┐
│ STEP 4: SERVER SHOOTS DOWN PIPE      │
│ Server routes request down the open  │
│ pipe straight to laptop:3000!        │
│ Visitor receives your live web app!  │
└──────────────────────────────────────┘
```

---

### 3. 📁 Project Folder Structure (With Node.js Equivalents)

```text
go-ngrok/
├── cmd/
│   ├── server/main.go        (Server entry point)
│   └── client/main.go        (Client entry point)
├── internal/
│   ├── client/               (Client core connection engine)
│   │   ├── forwarder/        (Bridges stream to localhost:3000)
│   │   └── telemetry/        (Live terminal UI dashboard)
│   ├── server/               (Server core connection engine)
│   │   ├── registry/         (Subdomain phonebook + grace period)
│   │   ├── router/           (Extracts subdomain from Host header)
│   │   ├── proxy/            (Reverse proxy + stream semaphore)
│   │   ├── middleware/       (Panic recovery safety net)
│   │   ├── httpserver/       (Public HTTP listener on :8080)
│   │   └── lifecycle/        (Graceful shutdown & draining)
│   ├── protocol/             (Message structs + framing codec)
│   ├── config/               (Structured slog configuration)
│   ├── inspector/            (Ring buffer, capture, web replay)
│   └── metrics/              (Prometheus gauges, counters, hist)
├── go.mod                    (Dependencies & Go version)
└── go.sum                    (Cryptographic checksums)
```

#### What each folder does (with Node.js equivalents):

| Go Folder / File | What It Does | Node.js / Express Equivalent |
|---|---|---|
| `cmd/server/main.go` | Entry point for server binary | `server.js` run with `node server.js` |
| `cmd/client/main.go` | Entry point for client CLI binary | `bin/client.js` run with `node client.js` |
| `internal/` | Packages private to this project. The **Go compiler forbids** outside modules from importing anything inside `internal/`! | Code you do NOT export in `package.json` `main`/`exports`. In Node it's an honor system; in Go the compiler enforces it! |
| `internal/client/` | Client connection, handshake, auto-reconnect | `lib/client/` helper modules |
| `internal/client/forwarder/` | Forwards streams to `localhost:3000` | Local TCP proxy / pipe worker |
| `internal/server/registry/` | In-memory phonebook of connected tunnels | In-memory store (e.g. `Map` of sessions) |
| `internal/server/router/` | Parses HTTP `Host` header to get subdomain | Virtual host router middleware (`vhost`) |
| `internal/server/proxy/` | Reverse proxy that dials Yamux streams | Custom `http-proxy` transport |
| `internal/protocol/` | Binary / JSON message framing and decoding | Custom serialization / packet serializer |
| `internal/inspector/` | Ring buffer and HTTP replay engine | Request logger + replay dashboard |
| `go.mod` | Defines module path & direct dependencies | `package.json` |
| `go.sum` | Cryptographic hashes of dependencies | `package-lock.json` |

> 💡 **Where is `node_modules`?**  
> Go does **not** have a `node_modules` folder inside your repository. Instead, Go downloads and caches dependencies globally in your computer (`$GOPATH/pkg/mod`). This means 50 Go projects share the same cached libraries without eating 10 GB of disk space!

---

### 4. 🔄 Basic Program Flow: How Everything Connects

#### How a Go Program Starts:
1. Every executable Go program starts at `package main` inside `func main()`.
2. There are **two separate programs** in this repository:
   - Run the server: `go run cmd/server/main.go`
   - Run the client: `go run cmd/client/main.go`

#### How the Server Starts Two Listeners:
Our server is unique because it opens **two completely separate ports**:
1. **Port `:9000` (The Control Plane)**: Only developer laptops connect here. They authenticate, exchange hello packets, and open a persistent Yamux multiplexed session.
2. **Port `:8080` (The Data Plane)**: Public web browsers, curl, and Stripe webhooks visit here. The server extracts the subdomain from the `Host` header, looks up the developer in the registry, and pipes the HTTP request down that developer's Yamux session.

#### How Packages & Exports Work (Capitalization Rule):
In Node.js, you explicitly export functions: `module.exports = { connect }`.  
In Go, visibility is controlled by **capitalization**:
- **Starts with Uppercase (`StartListener`, `Registry`)**: Exported (public) — other packages can use it.
- **Starts with Lowercase (`handleConnection`, `tunnels`)**: Unexported (private) — only code inside the same package can see it.

---

### 5. 💡 Common Go Idioms for Node.js Developers

If you are coming from JavaScript / TypeScript, here is your quick translation cheat sheet for Go concepts used across this codebase:

#### 1. Goroutine (`go func()`)
- **Node.js**: Asynchronous Promise or worker thread. Node.js is single-threaded; long CPU work freezes the event loop.
- **Go**: `go myFunction()` launches a lightweight thread managed by Go's runtime. It starts with only ~2 KB of RAM! A single Go server can easily run 100,000 goroutines concurrently across multiple CPU cores.

#### 2. Channel (`chan`)
- **Node.js**: Like an `EventEmitter` or message queue.
- **Go**: A typed conduit for sending data between goroutines:
  ```go
  ch := make(chan string)
  go func() { ch <- "hello" }() // send
  msg := <-ch                   // receive (pauses until data arrives)
  ```

#### 3. `defer`
- **Node.js**: `try ... finally { cleanup() }`.
- **Go**: `defer` schedules a function call to execute **immediately before the surrounding function returns**:
  ```go
  conn, _ := net.Dial("tcp", addr)
  defer conn.Close() // Guaranteed to close when function exits!
  ```

#### 4. Error Handling (`if err != nil`)
- **Node.js**: `try { ... } catch (err) { ... }`.
- **Go**: Go does not have exceptions or try/catch. Functions return the result AND an error value as a pair:
  ```go
  data, err := doSomething()
  if err != nil {
      return fmt.Errorf("failed: %w", err)
  }
  ```

#### 5. `context.Context` (ctx)
- **Node.js**: `AbortController` and `AbortSignal` in the Fetch API.
- **Go**: A standard token passed down function chains to handle cancellation signals (e.g. user pressed Ctrl+C) and timeouts:
  ```go
  ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
  defer cancel()
  <-ctx.Done() // Unblocks when 5 seconds expire or cancel() is called!
  ```

#### 6. Structs & Methods (No Classes!)
- **Node.js**: ES6 `class Tunnel { constructor() { ... } }`.
- **Go**: Go has no `class` keyword. You define data in a `struct` and attach functions (methods) to it using a receiver:
  ```go
  type Tunnel struct { Subdomain string }
  func (t *Tunnel) IsActive() bool { return true }
  ```

#### 7. Interfaces (Implicit Contracts)
- **Node.js**: TypeScript `interface Reader { read(): Buffer }` requiring `implements Reader`.
- **Go**: Interfaces are **duck-typed and implicit**. If a struct has a `Read(p []byte) (n int, err error)` method, it automatically satisfies `io.Reader`. No `implements` keyword exists!

#### 8. Pointers (`*T`, `&x`)
- **Node.js**: Objects and arrays are always passed by reference; numbers/booleans are passed by value.
- **Go**: Everything is passed by value (copied) by default!
  - `&x` gives you the memory address of `x`.
  - `*p` reads or modifies the value at that memory address.
  - Passing a pointer (`*Registry`) allows a function to mutate the original struct without copying it.

#### 9. `sync.Mutex` vs `sync.RWMutex`
- **Node.js**: Not needed because JavaScript code runs on a single thread.
- **Go**: Multiple goroutines run across physical CPU cores simultaneously. If two goroutines write to a Go `map` at once, the program crashes!
  - `sync.Mutex`: A lock where only 1 goroutine can enter at a time.
  - `sync.RWMutex`: A smarter lock. Hundreds of goroutines can read at the same time (`RLock()`), but writing (`Lock()`) gets exclusive access.

#### 10. `sync/atomic` (Hardware CPU Operations)
- **Node.js**: Not applicable.
- **Go**: Special CPU instructions (`LOCK XADD`) that increment integers in a single clock cycle (~1ns) without locks, sleep, or context switches.

---

# 🌐 PART 1: DAYS 1 TO 5 (SERVER & CLIENT FOUNDATIONS)

---

## 📅 Day 1: TCP Foundations & Raw Connection Pipes (Server & Client)

### 1. 🌍 Real-World Example
Imagine you (Rahul) are building a web app on your laptop. You want to show it to a friend across the country. But your laptop is connected to your home Wi-Fi router.
Your home router has a **Firewall & NAT** (Network Address Translation). It allows you to visit websites, but it blocks anyone from the outside internet from reaching directly into your laptop.

On Day 1, we solve this by creating a **Public Meeting Point** (our Cloud Server):
- The **Server** runs on a public IP and opens port `:9000` (`net.Listen`), sitting and waiting for connections.
- The **Client** (Rahul's laptop) initiates an **outbound** call to `:9000` (`net.Dial`). Because it is outbound, Rahul's home router allows it!
- Once connected, both sides get a bidirectional pipe (`net.Conn`). Data flows back and forth instantly (`io.Copy`).
- When someone presses `Ctrl+C`, the server catches the signal and finishes cleanup cleanly (`sync.WaitGroup`).

---

### 2. 📊 Diagram: The Raw TCP Pipe

```text
┌──────────────────────────────────────┐
│ STEP 1: SERVER BINDS PORT            │
│ net.Listen("tcp", ":9000")           │
│ Server stands by waiting for calls.  │
└──────────────────┬───────────────────┘
                   │
                   ▼
┌──────────────────────────────────────┐
│ STEP 2: CLIENT DIALS OUTBOUND        │
│ net.Dial("tcp", "server:9000")       │
│ Rahul's laptop punches OUT through   │
│ his home router/NAT firewall.        │
└──────────────────┬───────────────────┘
                   │
                   ▼
┌──────────────────────────────────────┐
│ STEP 3: HANDSHAKE ACCEPTED           │
│ listener.Accept() returns net.Conn   │
│ Dedicated goroutine spawned:         │
│ go handleConnection(conn)            │
└──────────────────┬───────────────────┘
                   │
                   ▼
┌──────────────────────────────────────┐
│ STEP 4: LIVE DATA STREAM             │
│ io.Copy(conn, os.Stdin)              │
│ io.Copy(os.Stdout, conn)             │
│ Full-duplex conversation active!     │
└──────────────────┬───────────────────┘
                   │
                   ▼
┌──────────────────────────────────────┐
│ STEP 5: CLEAN SHUTDOWN               │
│ Ctrl+C -> ctx.Done() -> wg.Wait()    │
│ Workers finish; sockets are closed.  │
└──────────────────────────────────────┘
```

---

### 3. 📖 Beginner-Friendly Technical Terms Explained

- **`net.Conn` (Interface)**: Represents a live, two-way network connection. You can think of it as an open telephone call. You can `Read()` bytes coming from the other person, and `Write()` bytes to speak to them.
- **`net.Listener` (Interface)**: The server's "ear". It attaches to an address and port (like `:9000`) and waits for incoming connections.
- **`listener.Accept()`**: A blocking call. It pauses the program until a client connects. The moment a client arrives, it wakes up and returns a `net.Conn`.
- **`net.Dial("tcp", addr)`**: The client-side telephone dialer. It asks the operating system to establish a TCP connection to the specified address.
- **Goroutine (`go func()`)**: Go's lightweight execution thread. Unlike OS threads that consume megabytes of RAM, a goroutine starts with only ~2 KB of memory. This allows our server to handle tens of thousands of connections simultaneously.
- **`io.Copy(dst, src)`**: Go's built-in high-speed byte conveyor belt. It continuously reads data from `src` and writes it to `dst` until an EOF (End of File) or network disconnect occurs.
- **`sync.WaitGroup`**: A counter used to wait for a collection of goroutines to finish. We call `wg.Add(1)` when launching a worker, `wg.Done()` when the worker exits, and `wg.Wait()` to pause until all workers are done.
- **`slog`**: Go standard library's modern structured logger. Instead of unformatted strings, it outputs structured key-value pairs (e.g. `slog.Info("connected", "addr", remoteAddr)`).

---

### 4. 🛠️ How We Implemented It (Server & Client)

#### Server Side — `internal/server/listener.go`
The server binds to port `:9000` and loops forever accepting incoming client connections:

```go
func StartListener(ctx context.Context, addr string, expectedToken string, domainRoot string, reg *registry.Registry) error {
    lc := net.ListenConfig{}
    listener, err := lc.Listen(ctx, "tcp", addr)
    if err != nil {
        return fmt.Errorf("failed to bind control listener on %s: %w", addr, err)
    }
    defer listener.Close()

    var wg sync.WaitGroup

    // Close listener cleanly when context is cancelled (Ctrl+C)
    go func() {
        <-ctx.Done()
        listener.Close()
    }()

    for {
        conn, err := listener.Accept()
        if err != nil {
            select {
            case <-ctx.Done():
                wg.Wait()
                return nil
            default:
                continue
            }
        }

        wg.Add(1)
        go func(c net.Conn) {
            defer wg.Done()
            handleConnection(c, expectedToken, domainRoot, reg)
        }(conn)
    }
}
```

#### Client Side — `internal/client/connector.go`
The client dials out to the server and sets up full-duplex piping:

```go
func Connect(addr string) (net.Conn, error) {
    conn, err := net.Dial("tcp", addr)
    if err != nil {
        return nil, fmt.Errorf("connection failed: %w", err)
    }
    return conn, nil
}

func HandleEcho(conn net.Conn) {
    // Goroutine 1: Keyboard (Stdin) -> Server (conn)
    go func() {
        _, _ = io.Copy(conn, os.Stdin)
    }()

    // Main thread: Server (conn) -> Screen (Stdout)
    _, _ = io.Copy(os.Stdout, conn)
}
```

---

### 5. 🏛️ Where It Sits in Architecture

```text
Server Side:
cmd/server/main.go
  └─> server.StartListener() (:9000)
        └─> listener.Accept()
              └─> go handleConnection()

Client Side:
cmd/client/main.go
  └─> client.Connect("localhost:9000")
        └─> client.HandleEcho()
```

---

## 📅 Day 2: Protocol Framing & Handshake Authentication (Server & Client)

### 1. 🌍 Real-World Example
TCP has a fundamental characteristic: **it is a stream of continuous bytes, not individual packets**.
If Rahul writes two JSON messages quickly:
1. `{"token": "secret"}`
2. `{"subdomain": "rahul"}`

TCP may merge them into a single chunk: `{"token": "secret"}{"subdomain": "rahul"}`. A standard JSON parser will choke and crash because it doesn't know where the first message ends!

On Day 2, we solve this with **Framing and Handshake Security**:
- **Framing**: Every message is terminated with a newline character (`
`). The decoder knows: *read until `
`, parse that chunk, then repeat*.
- **Handshake**: When Rahul connects, he must present a valid passport (`HelloMessage`) within 5 seconds.
- **Anti-Slowloris Protection**: If a client connects and sends nothing, the 5-second `ReadDeadline` disconnects them immediately, preventing attackers from exhausting server connection slots.

---

### 2. 📊 Diagram: The Authenticated Handshake

```text
┌──────────────────────────────────────┐
│ STEP 1: CLIENT SENDS PASSPORT        │
│ HelloMessage encoded as JSON:        │
│ {                                    │
│   "type": "HELLO",                   │
│   "token": "dev-secret-token",       │
│   "subdomain": "rahul"               │
│ }\n  <-- Delimiter separates frames  │
└──────────────────┬───────────────────┘
                   │
                   ▼
┌──────────────────────────────────────┐
│ STEP 2: SERVER CHECKS DEADLINE       │
│ conn.SetReadDeadline(now + 5s)       │
│ • Client sends nothing? -> DROP!     │
│ • Secret token matches? -> PASS!     │
│ • Subdomain regex valid? -> PASS!    │
└──────────────────┬───────────────────┘
                   │
                   ▼
┌──────────────────────────────────────┐
│ STEP 3: SERVER CONFIRMS AUTH         │
│ AuthResponseMessage sent back:       │
│ {                                    │
│   "type": "AUTH_OK",                 │
│   "success": true,                   │
│   "assigned_url": "rahul.tunnel..."  │
│ }\n                                  │
└──────────────────┬───────────────────┘
                   │
                   ▼
┌──────────────────────────────────────┐
│ STEP 4: TIMEOUT CLEARED              │
│ conn.SetReadDeadline(time.Time{})    │
│ Timeout reset to unlimited for live  │
│ continuous tunnel streaming!         │
└──────────────────────────────────────┘
```

---

### 3. 📖 Beginner-Friendly Technical Terms Explained

- **Framing**: The process of separating an endless stream of raw network bytes into distinct, complete messages (using delimiters like `
` or length headers).
- **`json.NewEncoder` & `json.NewDecoder`**: Go tools that stream JSON encoding and decoding directly to/from an `io.Reader` or `io.Writer`. `Encode()` automatically appends a `
` delimiter.
- **Go Generics (`[T any]`)**: A language feature allowing functions to operate on any type safely. We wrote a single generic `ReadMessage[T any](r io.Reader) (*T, error)` that can parse any message struct without code duplication.
- **`conn.SetReadDeadline(time)`**: A socket-level timer. If no data arrives from the client before the deadline expires, the socket aborts with a timeout error.
- **Slowloris Attack**: A denial-of-service attack where an attacker opens many connections and transmits data painfully slowly (1 byte every few minutes) to exhaust the server's open socket limits.
- **`errors.Is(err, io.EOF)`**: Checks if the network connection was closed cleanly by the remote party (EOF stands for End of File).
- **`runtime.GOOS`**: A Go constant identifying the operating system (`windows`, `linux`, `darwin`). We send this in the handshake so the server knows what platform the client is on.

---

### 4. 🛠️ How We Implemented It (Server & Client)

#### Generic Protocol Codec — `internal/protocol/codec.go`
Handles byte-by-byte framed reading to prevent swallowing subsequent frames:

```go
func WriteMessage(w io.Writer, msg any) error {
    if w == nil { return errors.New("nil writer") }
    return json.NewEncoder(w).Encode(msg) // Automatically appends '
'
}

func ReadMessage[T any](r io.Reader) (*T, error) {
    if r == nil { return nil, errors.New("nil reader") }
    var target T
    var buf []byte
    singleByte := make([]byte, 1)

    // Read bytes until '\\n' delimiter
    for {
        n, err := r.Read(singleByte)
        if n > 0 {
            buf = append(buf, singleByte[0])
            if singleByte[0] == '\n' { break }
        }
        if err != nil {
            if errors.Is(err, io.EOF) && len(buf) > 0 { break }
            return nil, err
        }
    }
    if err := json.Unmarshal(buf, &target); err != nil {
        return nil, err
    }
    return &target, nil
}
```

#### Server Side Handshake — `internal/server/handshake.go`
Validates authentication and enforces a 5-second deadline:

```go
func PerformHandshake(conn net.Conn, validToken string, domainRoot string) (*protocol.HelloMessage, error) {
    conn.SetReadDeadline(time.Now().Add(5 * time.Second))
    defer conn.SetReadDeadline(time.Time{}) // Clear deadline on exit

    hello, err := protocol.ReadMessage[protocol.HelloMessage](conn)
    if err != nil { return nil, err }

    if hello.Token != validToken || !isValidSubdomain(hello.DesiredSubdomain) {
        _ = protocol.WriteMessage(conn, protocol.AuthResponseMessage{
            Type: protocol.MsgAuthErr, Success: false, ErrorMessage: "auth failed",
        })
        return nil, errors.New("handshake failed")
    }

    assignedURL := fmt.Sprintf("https://%s.%s", hello.DesiredSubdomain, domainRoot)
    _ = protocol.WriteMessage(conn, protocol.AuthResponseMessage{
        Type: protocol.MsgAuthOK, Success: true, AssignedURL: assignedURL,
    })
    return hello, nil
}
```

#### Client Side Handshake — `internal/client/handshake.go`
```go
func PerformClientHandshake(conn net.Conn, token, subdomain string) (*protocol.AuthResponseMessage, error) {
    conn.SetDeadline(time.Now().Add(5 * time.Second))
    defer conn.SetDeadline(time.Time{})

    hello := protocol.HelloMessage{
        Type: protocol.MsgHello, Token: token,
        DesiredSubdomain: subdomain, ClientVersion: "1.0.0", OSPlatform: runtime.GOOS,
    }
    if err := protocol.WriteMessage(conn, hello); err != nil { return nil, err }
    resp, err := protocol.ReadMessage[protocol.AuthResponseMessage](conn)
    if err != nil || !resp.Success { return nil, fmt.Errorf("rejected: %v", err) }
    return resp, nil
}
```

---

### 5. 🏛️ Where It Sits in Architecture

```text
Wire Protocol:
internal/protocol/
  ├── messages.go (HelloMessage, AuthResponseMessage)
  └── codec.go    (WriteMessage, ReadMessage[T])

Flow:
Client: PerformClientHandshake()
   │  Sends HelloMessage (JSON + '
')
   ▼
Server: PerformHandshake()
   │  Checks token & regex under 5s deadline
   ▼
Client receives AuthResponseMessage with assigned URL!
```

---

## 📅 Day 3: Connection Multiplexing with Yamux (Server & Client)

### 1. 🌍 Real-World Example
Rahul has only **one physical connection** open between his laptop and the server.
Now imagine 50 people visit `http://rahul.tunnel.dev:8080` at the exact same moment.
Does Rahul need to open 50 separate TCP connections through his home router? **No.**

On Day 3, we introduce **Yamux (Yet Another Multiplexer)**:
- Think of the single TCP connection as a **train track**.
- Yamux allows multiple **train cars (Virtual Streams)** to travel down the track independently.
- The server creates a new virtual stream (`session.OpenStream()`) whenever a visitor arrives.
- Rahul's laptop picks up that stream (`session.AcceptStream()`) and handles it independently.
- If Stream #1 is downloading a large 50 MB video, Stream #2 (loading a 1 KB text page) does not get blocked!

---

### 2. 📊 Diagram: One Track, Many Virtual Streams

```text
┌──────────────────────────────────────┐
│ VISITORS ARRIVE AT SERVER (:8080)    │
│ Visitor 1: GET /index.html           │
│ Visitor 2: POST /api/checkout        │
│ Visitor 3: GET /avatar.png           │
└──────────────────┬───────────────────┘
                   │
                   ▼
┌──────────────────────────────────────┐
│ YAMUX SERVER CREATES VIRTUAL STREAMS │
│ All 3 streams travel over the SAME   │
│ single physical TCP connection:      │
│                                      │
│ =====[ ONE PHYSICAL TCP WIRE ]====== │
│   ├── [Stream ID: 1] -> Visitor 1    │
│   ├── [Stream ID: 3] -> Visitor 2    │
│   └── [Stream ID: 5] -> Visitor 3    │
│ ==================================== │
└──────────────────┬───────────────────┘
                   │
                   ▼
┌──────────────────────────────────────┐
│ YAMUX CLIENT (RAHUL'S LAPTOP)        │
│ session.AcceptStream() loop          │
│ receives each stream separately:     │
│                                      │
│ go handleStream(Stream 1)            │
│ go handleStream(Stream 2)            │
│ go handleStream(Stream 3)            │
│ (All run concurrently in parallel!)  │
└──────────────────────────────────────┘
```

---

### 3. 📖 Beginner-Friendly Technical Terms Explained

- **Multiplexing (Muxing)**: Combining multiple distinct logical communication channels into one shared physical medium.
- **Yamux (`github.com/hashicorp/yamux`)**: HashiCorp's stream multiplexing library for Go, originally created for HashiCorp Nomad and Consul.
- **`yamux.Session`**: The controller of the multiplexed connection. It handles keepalives, flow control windows, and stream creation.
- **`yamux.Stream`**: A lightweight virtual channel. In Go, `yamux.Stream` implements the standard `net.Conn` interface, which means it can be used anywhere a standard network socket is expected!
- **Head-of-Line (HoL) Blocking**: A problem where a slow request at the front of a line halts all subsequent requests behind it. Multiplexing eliminates this by interleaving packets.
- **Keepalive Heartbeat**: Periodic lightweight ping packets sent by Yamux (every 15 seconds) to ensure the physical connection is still alive.

---

### 4. 🛠️ How We Implemented It (Server & Client)

#### Server Session — `internal/server/session.go`
```go
func NewYamuxServerSession(conn net.Conn) (*yamux.Session, error) {
    cfg := yamux.DefaultConfig()
    cfg.EnableKeepAlive = true
    cfg.KeepAliveInterval = 15 * time.Second
    cfg.ConnectionWriteTimeout = 10 * time.Second
    return yamux.Server(conn, cfg)
}
```

#### Client Session & Listener — `internal/client/session.go` & `stream_worker.go`
```go
func NewYamuxClientSession(conn net.Conn) (*yamux.Session, error) {
    cfg := yamux.DefaultConfig()
    cfg.EnableKeepAlive = true
    cfg.KeepAliveInterval = 15 * time.Second
    return yamux.Client(conn, cfg)
}

func ListenForServerStreams(session *yamux.Session, localTargetAddr string) {
    for {
        stream, err := session.AcceptStream()
        if err != nil { return }
        go forwarder.ForwardToLocal(stream, localTargetAddr)
    }
}
```

---

### 5. 🏛️ Where It Sits in Architecture

```text
Server Side:
internal/server/listener.go
  └─> session.go: NewYamuxServerSession(conn)
        └─> session.OpenStream() (per visitor request)

Client Side:
internal/client/
  ├── session.go:       NewYamuxClientSession(conn)
  └── stream_worker.go: ListenForServerStreams()
        └─> session.AcceptStream()
```

---

## 📅 Day 4: In-Memory Registry & Subdomain Routing (Server & Client)

### 1. 🌍 Real-World Example
Suppose 100 developers are using our server at the same time:
- `rahul.tunnel.dev` $
ightarrow$ Rahul's laptop
- `alice.tunnel.dev` $
ightarrow$ Alice's laptop
- `gaurav.tunnel.dev` $
ightarrow$ Gaurav's laptop

When a public visitor enters `http://rahul.tunnel.dev:8080/products` in their browser, how does the server know which developer should receive this request?

On Day 4, we build:
1. **The Subdomain Router**: Inspects the HTTP `Host` header sent by the browser (`Host: rahul.tunnel.dev:8080`), strips off the port and root domain, and extracts the target subdomain: `"rahul"`.
2. **The In-Memory Registry**: A thread-safe phonebook (`map[string]*Tunnel`) guarded by a `sync.RWMutex`.
3. **The Two-Listener Architecture**:
   - Port `:9000` (Control Server): Developers connect their CLI clients here.
   - Port `:8080` (Public Server): Public web visitors browse here.

---

### 2. 📊 Diagram: Subdomain Inspection & Routing

```text
┌──────────────────────────────────────┐
│ STEP 1: PUBLIC REQUEST ARRIVES       │
│ Browser calls:                       │
│ GET http://rahul.tunnel.dev:8080/api │
└──────────────────┬───────────────────┘
                   │
                   ▼
┌──────────────────────────────────────┐
│ STEP 2: ROUTER PARSES HOST HEADER    │
│ router.ExtractSubdomain(Host)        │
│ Input:  "rahul.tunnel.dev:8080"      │
│ Output: "rahul"                      │
└──────────────────┬───────────────────┘
                   │
                   ▼
┌──────────────────────────────────────┐
│ STEP 3: REGISTRY LOOKUP              │
│ reg.Get("rahul") via sync.RWMutex    │
│                                      │
│ Subdomain found in phonebook?        │
│ • NO  -> Return 404 Tunnel Not Found │
│ • YES -> Retrieve *yamux.Session     │
└──────────────────┬───────────────────┘
                   │
                   ▼
┌──────────────────────────────────────┐
│ STEP 4: FORWARD TO DEVELOPER         │
│ Request routed straight into         │
│ Rahul's active Yamux session!        │
└──────────────────────────────────────┘
```

---

### 3. 📖 Beginner-Friendly Technical Terms Explained

- **HTTP `Host` Header**: A mandatory header in HTTP/1.1 and HTTP/2 that specifies the domain name the client is requesting (e.g. `Host: rahul.tunnel.dev`).
- **Virtual Host (vhost) Routing**: Hosting thousands of different websites on a single public IP address by routing traffic according to the `Host` header.
- **`sync.RWMutex` (Read-Write Mutex)**: Allows hundreds of readers to check subdomains simultaneously (`RLock()`), but requires exclusive access (`Lock()`) when registering or unregistering tunnels.
- **Comma-ok Idiom**: Idiomatic Go pattern to check if a key exists in a map: `tunnel, ok := r.tunnels["rahul"]`.
- **`net.SplitHostPort`**: Safely splits `"domain.com:8080"` into `"domain.com"` and `"8080"`, handling IPv6 addresses (`"[::1]:8080"`) correctly.
- **Constructor Pattern (`NewRegistry`)**: Factory function in Go that allocates and returns initialized struct pointers with maps ready to use.

---

### 4. 🛠️ How We Implemented It (Server & Client)

#### Server Registry & Router — `internal/server/registry/registry.go` & `router/router.go`
```go
type Registry struct {
    mu      sync.RWMutex
    tunnels map[string]*Tunnel
}

func (r *Registry) Register(subdomain string, session *yamux.Session, addr, token string) error {
    r.mu.Lock()
    defer r.mu.Unlock()
    if _, exists := r.tunnels[subdomain]; exists {
        return fmt.Errorf("subdomain '%s' already registered", subdomain)
    }
    r.tunnels[subdomain] = &Tunnel{
        Subdomain: subdomain, Session: session, ClientAddr: addr, Token: token, State: StateActive,
    }
    return nil
}

func (r *Registry) Get(subdomain string) (*Tunnel, bool) {
    r.mu.RLock()
    defer r.mu.RUnlock()
    t, ok := r.tunnels[subdomain]
    return t, ok && t.State == StateActive
}

func ExtractSubdomain(hostHeader, rootDomain string) (string, error) {
    host, _, _ := net.SplitHostPort(hostHeader)
    suffix := "." + rootDomain
    if !strings.HasSuffix(host, suffix) { return "", fmt.Errorf("invalid host") }
    return strings.TrimSuffix(host, suffix), nil
}
```

#### Client Subdomain Request & Conflict Handling — `cmd/client/main.go`
```go
token := "dev-secret-token"
desiredSubdomain := "rahul"

authResp, err := client.PerformClientHandshake(conn, token, desiredSubdomain)
if err != nil {
    // If subdomain is already taken, server returns MsgAuthErr
    // Client prints clean explanation and exits
    slog.Error("handshake failed", "err", err)
    return
}
fmt.Printf("🚀 TUNNEL LIVE AT: %s
", authResp.AssignedURL)
```

---

### 5. 🏛️ Where It Sits in Architecture

```text
Server Side:
cmd/server/main.go
  ├─> registry.NewRegistry()
  ├─> httpserver.StartPublicListener() (:8080)
  │     └─> router.ExtractSubdomain()
  │     └─> registry.Get()
  └─> server.StartListener() (:9000)
        └─> registry.Register()

Client Side:
cmd/client/main.go
  └─> client.PerformClientHandshake()
        └─> requests desiredSubdomain ("rahul")
        └─> checks resp.Success & ErrorMessage
```

---

## 📅 Day 5: End-to-End Reverse Proxying & Local Forwarder (Server & Client)

### 1. 🌍 Real-World Example
This was the major milestone day where the full loop was completed!
- Rahul is running an API locally on `http://localhost:3000`.
- A customer in New York opens `http://rahul.tunnel.dev:8080/users`.

How does the server transfer the HTTP request down to Rahul's laptop without a public IP on Rahul's machine?
- Standard Go `httputil.ReverseProxy` wants to dial over the internet using standard TCP.
- **The Core Trick**: We hijacked `http.Transport.DialContext`. Instead of dialing the internet, we told it: *"Call `tunnel.Session.OpenStream()`!"*
- On Rahul's laptop, the **Local Forwarder** receives the virtual stream, dials `localhost:3000`, and links the two together with `io.Copy`.
- Rahul's local web app responds, and the response streams all the way back to the user in New York!

---

### 2. 📊 Diagram: The End-to-End Reverse Proxy Loop

```text
┌──────────────────────────────────────┐
│ 1. VISITOR BROWSER                   │
│ GET /users                           │
└──────────────────┬───────────────────┘
                   │
                   ▼
┌──────────────────────────────────────┐
│ 2. SERVER: httputil.ReverseProxy     │
│ Hijacked DialContext opens a Yamux   │
│ virtual stream to Rahul's laptop     │
└──────────────────┬───────────────────┘
                   │
                   ▼ (Yamux Virtual Stream)
┌──────────────────────────────────────┐
│ 3. CLIENT: stream_worker.go          │
│ session.AcceptStream() gets stream   │
└──────────────────┬───────────────────┘
                   │
                   ▼
┌──────────────────────────────────────┐
│ 4. FORWARDER: forwarder.go           │
│ net.Dial("tcp", "localhost:3000")    │
│ Connects to Rahul's actual web app   │
└──────────────────┬───────────────────┘
                   │
                   ▼
┌──────────────────────────────────────┐
│ 5. BIDIRECTIONAL io.Copy PIPE        │
│ • Stream -> Local App (Request Body) │
│ • Local App -> Stream (Response Body)│
└──────────────────┬───────────────────┘
                   │
                   ▼
┌──────────────────────────────────────┐
│ 6. VISITOR GETS 200 OK + JSON DATA!  │
└──────────────────────────────────────┘
```

---

### 3. 📖 Beginner-Friendly Technical Terms Explained

- **Reverse Proxy**: A server that sits in front of backend applications and forwards client requests to those backends, returning the results to the client.
- **`httputil.ReverseProxy`**: Go's production reverse proxy engine. It handles header modifications, connection recycling, and streaming responses automatically.
- **`http.Transport.DialContext`**: The low-level dialer callback that establishes network connections. Hijacking this function allows redirecting traffic over custom network transports (like Yamux) rather than raw TCP.
- **Bidirectional Piping**: Running two parallel `io.Copy` goroutines (one for uplink, one for downlink) to bridge two network sockets together.
- **502 Bad Gateway**: The HTTP error code returned when the proxy cannot connect to the backend (e.g. if Rahul forgot to start his local app on `localhost:3000`).

---

### 4. 🛠️ How We Implemented It (Server & Client)

#### Server Reverse Proxy Hijack — `internal/server/proxy/proxy.go`
```go
proxy := &httputil.ReverseProxy{
    Director: func(req *http.Request) {
        req.URL.Scheme = "http"
        req.URL.Host = r.Host
        req.Host = r.Host // Preserve Host header for local backend
    },
    Transport: &http.Transport{
        DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
            // Hijack dialer: open a Yamux virtual stream to Rahul's laptop!
            return tunnel.Session.OpenStream()
        },
    },
}
proxy.ServeHTTP(w, r)
```

#### Client Local Forwarder — `internal/client/forwarder/forwarder.go`
```go
func ForwardToLocal(stream net.Conn, localAddr string) {
    defer stream.Close()
    localConn, err := net.Dial("tcp", localAddr)
    if err != nil {
        raw502 := "HTTP/1.1 502 Bad Gateway

Content-Type: text/plain



Local app offline.
"
        _, _ = stream.Write([]byte(raw502))
        return
    }
    defer localConn.Close()

    errChan := make(chan error, 2)
    go func() { _, err := io.Copy(localConn, stream); errChan <- err }()
    go func() { _, err := io.Copy(stream, localConn); errChan <- err }()
    _ = <-errChan
}
```

---

### 5. 🏛️ Where It Sits in Architecture

```text
Visitor Browser
      │ (GET /users)
      ▼
Port :8080 Public HTTP Server
      │
      ▼
proxy.NewTunnelProxy()
      │ (DialContext hijacked -> tunnel.Session.OpenStream())
      ▼
========================================
Yamux Physical Connection (Port :9000)
========================================
      │
      ▼
Client: ListenForServerStreams()
      │
      ▼
forwarder.ForwardToLocal()
      │ (net.Dial("tcp", "localhost:3000"))
      ▼
Rahul's Web App (localhost:3000)
```

---

# 🛡️ PART 2: DAYS 6 TO 10 (SERVER & CLIENT PRODUCTION HARDENING)

---

## 📅 Day 6: Server Grace Period & Client Auto-Reconnect (Server & Client)

### 1. 🌍 Real-World Example
Imagine Rahul is demonstrating his project to clients on `http://rahul.tunnel.dev:8080`.
Suddenly, his laptop Wi-Fi blips for 3 seconds.

**Without Grace Period**:
- The server sees the connection close and deletes `"rahul"` immediately.
- A competitor or another developer runs `tunnel --subdomain rahul` and claims it!
- Rahul reconnects 3 seconds later and gets rejected: `"Subdomain already taken!"`. His live demo is ruined.

**With Day 6 Grace Period (The Reserved Table Pattern)**:
- When the socket closes, the server moves the tunnel to `StateGracePeriod` and starts a **45-second reservation timer**.
- If a stranger tries to claim `"rahul"`, the server rejects them: *"Reserved in Grace Period!"*.
- When Rahul's laptop auto-reconnects, it presents its secret token.
- The server verifies the token matches via `Reattach()`, restores the tunnel to `StateActive`, and reconnects the live traffic with zero downtime.
- A background cleaner (`StartCleaner`) runs every 5 seconds to sweep and delete reservations that were never claimed.

---

### 2. 📊 Diagram: The Grace Period State Machine

```text
┌──────────────────────────────────────┐
│ RAHUL'S WI-FI BLIPS (TCP CLOSED)     │
└──────────────────┬───────────────────┘
                   │
                   ▼
┌──────────────────────────────────────┐
│ SERVER PUTS TUNNEL IN GRACE PERIOD   │
│ • State = StateGracePeriod           │
│ • GraceExpiry = Now() + 45s          │
│ • Session = nil (dead socket freed)  │
└──────────────────┬───────────────────┘
                   │
         ┌─────────┴─────────┐
         │                   │
         ▼ (Case A)          ▼ (Case B)
┌─────────────────┐ ┌──────────────────┐
│ STRANGER TRIES  │ │ RAHUL RECONNECTS │
│ TO CLAIM SUBDOM │ │ WITH VALID TOKEN │
│                 │ │                  │
│ Token Mismatch! │ │ Token Matches!   │
│ REJECTED (409)  │ │ Reattach() OK!   │
│ Subdomain safe! │ │ State = ACTIVE   │
└─────────────────┘ └──────────────────┘
```

---

### 3. 📖 Beginner-Friendly Technical Terms Explained

- **State Machine**: An architectural model where a system exists in one of a finite number of states (`StateActive` vs `StateGracePeriod`), with strict rules defining transitions between them.
- **Subdomain Hijacking**: A vulnerability where an attacker claims an abandoned or temporarily dropped subdomain to impersonate a service or steal webhook payloads.
- **`Reattach()` Function**: Validates that `existing.Token == incoming.Token`. If valid, it binds the newly connected Yamux session to the preserved subdomain and sets `State = StateActive`.
- **`time.NewTicker`**: An interval timer channel in Go. It fires a timestamp at regular intervals (e.g. every 5 seconds) to trigger maintenance tasks like sweeping expired grace period records.
- **Exponential Backoff with Full Jitter**: The client-side reconnect algorithm. It calculates delays exponentially ($1(1s, 2s, 4s, 8s...)) and adds random milliseconds ("jitter") so that 1,000 reconnecting clients do not crash the server at the exact same moment (Thundering Herd Problem).

---

### 4. 🛠️ How We Implemented It (Server & Client)

#### Server Grace Period & Reattach — `internal/server/registry/registry.go`
```go
func (r *Registry) MarkGracePeriod(subdomain string, graceDuration time.Duration) {
    r.mu.Lock()
    defer r.mu.Unlock()
    if tunnel, ok := r.tunnels[subdomain]; ok {
        tunnel.State = StateGracePeriod
        tunnel.GraceExpiry = time.Now().Add(graceDuration)
        tunnel.Session = nil // Clear dead socket
    }
}

func (r *Registry) Reattach(subdomain, token string, newSession *yamux.Session, addr string) error {
    r.mu.Lock()
    defer r.mu.Unlock()
    tunnel, ok := r.tunnels[subdomain]
    if !ok || tunnel.State != StateGracePeriod { return errors.New("cannot reattach") }
    if time.Now().After(tunnel.GraceExpiry) { return errors.New("grace period expired") }
    if tunnel.Token != token { return errors.New("unauthorized token") }

    tunnel.State = StateActive
    tunnel.Session = newSession
    tunnel.ClientAddr = addr
    tunnel.GraceExpiry = time.Time{}
    return nil
}
```

#### Client Auto-Reconnect with Jitter — `internal/client/reconnect.go`
```go
func RetryWithBackoff(ctx context.Context, cfg BackoffConfig, opName string, op func() error) error {
    attempt := 0
    for {
        attempt++
        if err := op(); err == nil { return nil }
        if ctx.Err() != nil { return ctx.Err() }

        // Exponential backoff: Base * 2^(attempt-1)
        calculated := float64(cfg.BaseDelay) * math.Pow(2, float64(attempt-1))
        if calculated > float64(cfg.MaxDelay) { calculated = float64(cfg.MaxDelay) }

        // Full Jitter (AWS recommended): random between 0 and calculated
        jittered := time.Duration(rand.Float64() * calculated)

        select {
        case <-ctx.Done():
            return ctx.Err() // Instant exit on Ctrl+C! No 15-second hang!
        case <-time.After(jittered):
        }
    }
}
```

---

### 5. 🏛️ Where It Sits in Architecture

```text
Server Side:
internal/server/registry/
  └── registry.go
        ├── MarkGracePeriod(subdomain, 45s)
        ├── Reattach(subdomain, token, session)
        └── StartCleaner(ctx, 5s ticker)

Client Side:
cmd/client/main.go
  └─> client.RetryWithBackoff()
        └─> Exponential backoff + Full Jitter loop
        └─> Context-aware instant unblock
```

---

## 📅 Day 7: Live Traffic Inspector & Webhook Replay (Server & Client)

### 1. 🌍 Real-World Example
Suppose Rahul is integrating Stripe payment webhooks on `localhost:3000`.
Stripe fires a `POST /webhook` event with customer checkout data.
Rahul had a typo in his database code on line 42, so his handler crashed with a 500 error!
Does Rahul have to take out his credit card and make another real payment to test his bug fix? **No!**

On Day 7, we built the **Request Capture & Replay Engine**:
- When an HTTP request arrives, the inspector intercepts the request path, headers, and body.
- It stores each request inside a **Ring Buffer (Circular Queue)** with a maximum capacity of 100 items. Once 100 requests are stored, new requests overwrite the oldest ones—meaning memory usage remains completely flat forever!
- With one click on the local dashboard (`:4040`), Rahul triggers `ReplayRequest()`. The engine reconstructs the exact original HTTP POST request and fires it directly into `localhost:3000` so Rahul can debug his fix in 1 second.

---

### 2. 📊 Diagram: Capture, Ring Buffer & Replay

```text
┌──────────────────────────────────────┐
│ INCOMING STRIPE PAYMENT WEBHOOK      │
│ POST /webhook (Customer Paid $50)    │
└──────────────────┬───────────────────┘
                   │
                   ▼
┌──────────────────────────────────────┐
│ TEE-READER CAPTURE PIPELINE          │
│ Copies body to buffer; original      │
│ request continues to the local app   │
└──────────────────┬───────────────────┘
                   │
                   ▼
┌──────────────────────────────────────┐
│ RING BUFFER (Fixed Capacity: 100)    │
│ [Req 1] [Req 2] ... [Req 100]        │
│ When full: cursor wraps around       │
│ memory capped permanently at ~2 MB!  │
└──────────────────┬───────────────────┘
                   │
                   ▼ (Click "Replay")
┌──────────────────────────────────────┐
│ REPLAY ENGINE                        │
│ Rebuilds identical HTTP POST request │
│ Adds: X-GoNgrok-Replayed: true       │
│ Fires straight into localhost:3000!  │
└──────────────────────────────────────┘
```

---

### 3. 📖 Beginner-Friendly Technical Terms Explained

- **Ring Buffer (Circular Queue)**: A fixed-size array where a cursor index moves forward and wraps around using modulo math (`cursor = (cursor + 1) % capacity`). It provides $O(1)$ constant-time writes without allocating new memory.
- **The HTTP Body Single-Read Trap**: In Go, `r.Body` is an `io.ReadCloser`. It is a streaming network socket, not an array. Once you read it, the stream is empty! If you read the body to inspect it, the downstream app gets an empty request unless you restore it using `io.MultiReader`.
- **`io.TeeReader(r, w)`**: Works like a hardware plumbing T-joint. As bytes are read from `r`, a copy is written into `w` simultaneously.
- **`io.LimitReader(r, 1MB)`**: Caps reads at 1 megabyte. Prevents malicious actors from sending a 10 GB file that consumes all available server RAM.
- **Webhook Replay**: Re-executing a historical HTTP request without requiring the original third-party service (like Stripe or GitHub) to re-send it.

---

### 4. 🛠️ How We Implemented It (Server & Client)

#### Server Request Pass-Through — `internal/server/proxy/proxy.go`
The server streams the visitor's raw HTTP request bytes directly down the Yamux virtual stream without buffering or consuming `req.Body`, guaranteeing byte-for-byte fidelity.

#### Client Ring Buffer & 1-Click Replay — `internal/inspector/storage.go` & `replay.go`
```go
type RingBuffer struct {
    mu       sync.RWMutex
    capacity int
    items    []*RequestRecord
    cursor   int
    isFull   bool
}

func (rb *RingBuffer) Add(record *RequestRecord) {
    rb.mu.Lock()
    defer rb.mu.Unlock()
    rb.items[rb.cursor] = record
    rb.cursor = (rb.cursor + 1) % rb.capacity
    if rb.cursor == 0 { rb.isFull = true }
}

func ReplayRequest(record *RequestRecord, localTargetAddr string) (*http.Response, int64, error) {
    targetURL := fmt.Sprintf("%s%s", localTargetAddr, record.Path)
    bodyReader := bytes.NewReader([]byte(record.RequestBody))
    req, _ := http.NewRequest(record.Method, targetURL, bodyReader)
    for k, v := range record.Headers { req.Header.Set(k, v) }
    req.Header.Set("X-GoNgrok-Replayed", "true")

    startTime := time.Now()
    resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
    return resp, time.Since(startTime).Milliseconds(), err
}
```

---

### 5. 🏛️ Where It Sits in Architecture

```text
Server Side:
cmd/server/main.go
  └─> proxy.NewTunnelProxy()
        └─> Streams raw HTTP request over Yamux

Client Side (Developer's Laptop):
cmd/client/main.go
  ├─> inspector.NewRingBuffer(100)
  ├─> forwarder.SetInspectorStorage()
  ├─> inspector.NewServer(":4040") (Dashboard UI)
  │     ├─> GET  /api/requests (reads RingBuffer)
  │     └─> POST /api/replay   (calls ReplayRequest)
  └─> forwarder.ForwardToLocal()
        ├─> io.TeeReader (captures to RingBuffer)
        └─> io.Copy (forwards to localhost:3000)
```

---

## 📅 Day 8: Abuse Controls — Semaphores & Panic Recovery (Server & Client)

### 1. 🌍 Real-World Example
Imagine our server is hosting **500 developers** across the country.
Two critical failure modes can happen:
1. **The Flooder**: A botnet sends 5,000 rapid requests to `http://rahul.tunnel.dev:8080`. Rahul's laptop would freeze, and the server would run out of file descriptors.
2. **The Nil Pointer Panic**: A visitor sends an unexpected, malformed header to Alice's tunnel. Alice's handler hits an unhandled `nil` pointer dereference in Go.

In standard Go, **an unhandled panic in an HTTP goroutine crashes the entire server process!**
All 500 developers would be disconnected instantly!

On Day 8, we implemented **Abuse Shields**:
- **Stream Semaphore**: Each tunnel gets a semaphore capping concurrent in-flight requests (e.g. max 100). The 101st request gets an immediate `503 Service Unavailable`, shielding Rahul's laptop from crashing.
- **Recoverer Middleware**: A safety net wrapping every request. If any handler panics, `recover()` catches the crash, logs the line number (`debug.Stack()`), returns `500 Internal Server Error` to that single visitor, and **keeps the server alive** for all other 499 developers!

---

### 2. 📊 Diagram: Semaphore Gatekeeper & Panic Safety Net

```text
┌──────────────────────────────────────┐
│ VISITOR REQUEST ARRIVES AT SERVER    │
└──────────────────┬───────────────────┘
                   │
                   ▼
┌──────────────────────────────────────┐
│ 1. RECOVERER MIDDLEWARE              │
│ Sets up safety net:                  │
│ defer func() {                       │
│   if err := recover(); err != nil {  │
│     log stack & return HTTP 500      │
│   }                                  │
│ }()                                  │
└──────────────────┬───────────────────┘
                   │
                   ▼
┌──────────────────────────────────────┐
│ 2. STREAM SEMAPHORE (Max: 100)       │
│ Non-blocking chan struct{} check:    │
│                                      │
│ Has available stream token?          │
│ • NO  -> Return 503 Overloaded       │
│ • YES -> Token acquired, continue!   │
└──────────────────┬───────────────────┘
                   │
                   ▼
┌──────────────────────────────────────┐
│ 3. PROXY EXECUTION                   │
│ • Normal -> 200 OK sent to visitor   │
│ • PANIC! -> Caught by recover()!     │
│   Server stays ALIVE for all devs!   │
└──────────────────────────────────────┘
```

---

### 3. 📖 Beginner-Friendly Technical Terms Explained

- **Semaphore**: A synchronization tool that controls access to a common resource by multiple concurrent processes.
- **Zero-Allocation Channel (`chan struct{}`)**: In Go, `struct{}` occupies **0 bytes of memory**. Using a buffered channel of `chan struct{}` creates an ultra-fast, zero-allocation counting semaphore.
- **Non-blocking Channel Select**:
  ```go
  select {
  case s.tokens <- struct{}{}: // Acquired token!
  default: // Channel full! Exit immediately without waiting!
  }
  ```
- **`defer recover()`**: Go's exception handling idiom. `recover()` only works when called inside a `defer` function. It captures an active panic, stops process termination, and returns the error value.
- **`runtime/debug.Stack()`**: Generates a human-readable text dump of the exact stack trace, filenames, and line numbers where a panic was triggered.
- **HTTP 502 Bad Gateway**: Error code returned by the client forwarder when the local backend application (`localhost:3000`) is offline.

---

### 4. 🛠️ How We Implemented It (Server & Client)

#### Server Stream Semaphore & Panic Recovery — `internal/server/proxy/semaphore.go` & `middleware/recovery.go`
```go
type StreamSemaphore struct {
    tokens chan struct{}
    max    int
}

func (s *StreamSemaphore) TryAcquire() bool {
    select {
    case s.tokens <- struct{}{}: return true
    default: return false // Overloaded! Return HTTP 503 immediately!
    }
}

func Recoverer(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        defer func() {
            if rvr := recover(); rvr != nil {
                slog.Error("panic recovered", "err", rvr, "stack", string(debug.Stack()))
                http.Error(w, "500 Internal Server Error", http.StatusInternalServerError)
            }
        }()
        next.ServeHTTP(w, r)
    })
}
```

#### Client Concurrency Resilience & 502 Shield — `internal/client/forwarder/forwarder.go`
```go
func ForwardToLocal(stream net.Conn, localAddr string) {
    defer stream.Close()
    localConn, err := net.Dial("tcp", localAddr)
    if err != nil {
        raw502 := "HTTP/1.1 502 Bad Gateway

Content-Type: text/plain



Local app offline.
"
        _, _ = stream.Write([]byte(raw502))
        return
    }
    defer localConn.Close()

    errChan := make(chan error, 2)
    go func() { _, e := io.Copy(localConn, stream); errChan <- e }()
    go func() { _, e := io.Copy(stream, localConn); errChan <- e }()
    _ = <-errChan // Synchronize termination: prevents leaking goroutines!
}
```

---

### 5. 🏛️ Where It Sits in Architecture

```text
Server Side:
cmd/server/main.go
  └─> proxy.NewTunnelProxy()
        ├─> StreamSemaphore.TryAcquire() (capping at 100)
        ├─> middleware.Recoverer (panic safety net)
        └─> <-ctx.Done() (visitor disconnect cancel)

Client Side:
cmd/client/main.go
  └─> client.ListenForServerStreams()
        └─> go forwarder.ForwardToLocal() (per stream)
              ├─> net.Dial("localhost:3000")
              │     └─> Failure: 502 Bad Gateway Shield
              └─> errChan (zero goroutine leak sync)
```

---

## 📅 Day 9: Production Observability & Live Telemetry (Server & Client)

### 1. 🌍 Real-World Example
An engineering team needs to answer:
- *"How many tunnels are connected right now?"*
- *"What is our 99th percentile ($p99$) request latency?"*
- *"How much bandwidth did Rahul consume today?"*

You cannot answer this by reading terminal logs. You need **Prometheus metrics** scraped into Grafana charts.

**The Go ResponseWriter Trap**: Go's standard `http.ResponseWriter` only has two primary methods: `WriteHeader(code)` and `Write([]byte)`. Once called, the data is pushed onto the network wire. It does not remember what status code was sent or how many bytes were written!
On Day 9, we built the **ResponseWriterWrapper**:
- It embeds the real `http.ResponseWriter`.
- It overrides `WriteHeader` to capture `rw.StatusCode`.
- It overrides `Write` to accumulate `rw.BytesWritten`.
- When the request completes, `InstrumentHandler()` records everything into Prometheus Gauges, Counters, and Histograms in a single call.
- On the client side, we built a **Live Terminal Dashboard** using hardware-speed `sync/atomic` counters!

---

### 2. 📊 Diagram: The Metrics Interceptor Pipeline

```text
┌──────────────────────────────────────┐
│ 1. VISITOR REQUEST STARTS            │
│ Start stopwatch: t0 = time.Now()     │
│ ActiveStreams.WithLabel("rahul").Inc │
└──────────────────┬───────────────────┘
                   │
                   ▼
┌──────────────────────────────────────┐
│ 2. WRAP RESPONSE WRITER              │
│ rw := NewResponseWriterWrapper(w)    │
│ (Embeds real writer, records stats)  │
└──────────────────┬───────────────────┘
                   │
                   ▼
┌──────────────────────────────────────┐
│ 3. HANDLER EXECUTION                 │
│ • rw.WriteHeader(200) -> Saves 200   │
│ • rw.Write(json) -> Adds byte count  │
│ (Data still streams to real visitor) │
└──────────────────┬───────────────────┘
                   │
                   ▼
┌──────────────────────────────────────┐
│ 4. REQUEST FINISHES (DEFER BLOCK)    │
│ ActiveStreams.WithLabel("rahul").Dec │
│ InstrumentHandler():                 │
│ • RequestsTotal counter += 1         │
│ • RequestDuration histogram observed │
│ • BytesTransferred counter recorded  │
└──────────────────────────────────────┘
```

---

### 3. 📖 Beginner-Friendly Technical Terms Explained

- **Prometheus**: An industry-standard open-source monitoring and alerting toolkit that pulls (scrapes) numerical metrics from endpoints like `/metrics`.
- **Gauge**: A metric representing a single numerical value that can arbitrarily go up and down (e.g. `tunnel_active_tunnels`, `tunnel_active_streams`).
- **Counter**: A cumulative metric that only ever increases (or resets to zero on restart). Example: `tunnel_requests_total`, `tunnel_bytes_transferred_total`.
- **Histogram**: Samples observations (usually request durations or response sizes) and counts them into configurable buckets. This allows calculating percentiles ($p50$, $p90$, $p99$).
- **Struct Embedding (Composition)**: Putting `http.ResponseWriter` anonymously inside our wrapper struct. Go automatically forwards any un-overridden methods (like `Header()`) to the inner instance!
- **`sync/atomic`**: Low-level CPU hardware atomic operations (`LOCK XADD`). Allows updating counters across hundreds of concurrent streams in ~1 nanosecond without any locks.

---

### 4. 🛠️ How We Implemented It (Server & Client)

#### Server ResponseWriterWrapper & Prometheus — `internal/metrics/metrics.go`
```go
type ResponseWriterWrapper struct {
    http.ResponseWriter       // Anonymous embedding
    StatusCode          int   // Captured status (e.g. 200, 503)
    BytesWritten        int64 // Captured body byte count
}

func (rw *ResponseWriterWrapper) WriteHeader(code int) {
    rw.StatusCode = code
    rw.ResponseWriter.WriteHeader(code)
}

func (rw *ResponseWriterWrapper) Write(b []byte) (int, error) {
    n, err := rw.ResponseWriter.Write(b)
    rw.BytesWritten += int64(n)
    return n, err
}
```

#### Client Live Terminal Dashboard with Atomics — `internal/client/telemetry/dashboard.go`
```go
type ClientStats struct {
    TotalRequests int64
    ActiveStreams int64
    TotalBytesIn  int64
    TotalBytesOut int64
    LastLatencyMs int64
}

func (td *TerminalDashboard) RecordRequest(latencyMs, bytesIn, bytesOut int64) {
    atomic.AddInt64(&td.Stats.TotalRequests, 1)
    atomic.AddInt64(&td.Stats.TotalBytesIn, bytesIn)
    atomic.AddInt64(&td.Stats.TotalBytesOut, bytesOut)
    atomic.StoreInt64(&td.Stats.LastLatencyMs, latencyMs)
}

func (td *TerminalDashboard) RenderBanner() {
    fmt.Printf("
============================================================
")
    fmt.Printf("🚀 Go-Ngrok Tunnel:  %s
", td.ServerURL)
    fmt.Printf("Forwarding:          %s -> %s
", td.ServerURL, td.TargetURL)
    fmt.Printf("Inspector Web:       http://localhost:4040
")
    fmt.Printf("============================================================
")
    fmt.Printf("Total Requests: %d | Active Streams: %d | Latency: %dms
",
        atomic.LoadInt64(&td.Stats.TotalRequests),
        atomic.LoadInt64(&td.Stats.ActiveStreams),
        atomic.LoadInt64(&td.Stats.LastLatencyMs),
    )
}
```

---

### 5. 🏛️ Where It Sits in Architecture

```text
Server Observability:
cmd/server/main.go
  └─> internal/metrics/metrics.go
        ├─> ResponseWriterWrapper (captures status & bytes)
        ├─> InstrumentHandler (Prometheus counters & histograms)
        └─> GET /metrics (:9090 for Grafana scrape)

Client Observability:
cmd/client/main.go
  └─> internal/client/telemetry/dashboard.go
        ├─> ClientStats (sync/atomic hardware counters)
        ├─> RecordRequest(latency, bytesIn, bytesOut)
        └─> RenderBanner() (Live terminal UI dashboard)
```

---

## 📅 Day 10: Graceful Shutdown & Zero-Downtime Drain (Server & Client)

### 1. 🌍 Real-World Example
Suppose a customer is checking out on Rahul's store. Their credit card was just charged, and the server is in the middle of writing back the order receipt.
At that exact second, the server administrator hits `Ctrl+C` to deploy an update.

**Without Graceful Shutdown (The Guillotine)**:
- The OS kills the Go process instantly.
- Sockets terminate with an `ERR_CONNECTION_RESET`.
- The customer was charged but received no receipt. Rahul's database is in an inconsistent state, and Rahul's client reports an unexpected EOF.

**With Day 10 Graceful Lifecycle Management**:
- `WaitForSignal()` intercepts `os.Interrupt` (`Ctrl+C`) or `syscall.SIGTERM` (Docker stop).
- The server **closes the front door**: it stops accepting *new* incoming connections.
- It calls `ShutdownHTTP()` with a **5-second deadline context**.
- It waits for active, in-flight requests to finish sending their responses cleanly.
- **Double `Ctrl+C` Safety Valve**: If the administrator is in an emergency and hits `Ctrl+C` a second time, the background listener catches it and executes an immediate `os.Exit(1)`.
- On the client side, pressing `Ctrl+C` wakes the backoff retry loop immediately and closes the Yamux session cleanly.

---

### 2. 📊 Diagram: The Graceful Shutdown Protocol

```text
┌──────────────────────────────────────┐
│ ADMIN PRESSES Ctrl+C (SIGINT/SIGTERM)│
└──────────────────┬───────────────────┘
                   │
                   ▼
┌──────────────────────────────────────┐
│ 1. WaitForSignal() TRAPS SIGNAL      │
│ OS signal received in Go channel.    │
│ Process does NOT terminate!          │
└──────────────────┬───────────────────┘
                   │
         ┌─────────┴─────────┐
         │                   │
         ▼ (Case A)          ▼ (Case B)
┌─────────────────┐ ┌──────────────────┐
│ USER IMPATIENT  │ │ NORMAL TEARDOWN  │
│ Hits Ctrl+C 2nd │ │ First Ctrl+C     │
│ time in a rush! │ │ starts 5s timer  │
│                 │ │                  │
│ os.Exit(1)      │ │ ShutdownHTTP()   │
│ Force quit now! │ │ starts drain     │
└─────────────────┘ └────────┬─────────┘
                             │
                             ▼
┌──────────────────────────────────────┐
│ 2. LOCK FRONT DOOR                   │
│ Listener stops accepting NEW traffic │
└──────────────────┬───────────────────┘
                   │
                   ▼
┌──────────────────────────────────────┐
│ 3. DRAIN IN-FLIGHT REQUESTS          │
│ Ongoing checkout finishes cleanly!   │
│ Customer gets their order receipt!   │
└──────────────────┬───────────────────┘
                   │
                   ▼
┌──────────────────────────────────────┐
│ 4. PROCESS EXITS WITH CODE 0         │
│ Clean shutdown; in-flight work done! │
└──────────────────────────────────────┘
```

---

### 3. 📖 Beginner-Friendly Technical Terms Explained

- **OS Signals**: Asynchronous notifications sent by the OS kernel to a process to notify it of an event (`SIGINT` = Interrupt from keyboard via Ctrl+C, `SIGTERM` = Termination request from Docker/K8s, `SIGKILL` = Force kill via `kill -9`).
- **`signal.Notify(chan, ...)`**: Registers a Go channel to receive specified system signals rather than allowing the operating system to take its default terminating action.
- **`context.WithTimeout`**: Creates a child context that automatically cancels itself after a specified duration (e.g. 5 seconds), ensuring shutdown does not hang forever on dead connections.
- **In-flight Request**: A request that has been received by the server and is actively executing, but whose response has not yet finished streaming back to the client.
- **Connection Draining**: The process of refusing new requests while allowing current in-flight requests to complete their work before shutting down.
- **`srv.Shutdown(ctx)`**: Go standard library method that gracefully stops an `http.Server` by closing listeners, closing idle connections, and waiting for active connections to become idle or until the context expires.

---

### 4. 🛠️ How We Implemented It (Server & Client)

#### Server Teardown & Request Draining — `internal/server/lifecycle/shutdown.go`
```go
func WaitForSignal() {
    sigChan := make(chan os.Signal, 1)
    signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
    sig := <-sigChan
    slog.Info("shutdown signal trapped", "sig", sig.String())

    go func() {
        secondSig := <-sigChan
        slog.Warn("emergency force quit", "sig", secondSig.String())
        os.Exit(1)
    }()
}

func ShutdownHTTP(srv *http.Server, timeout time.Duration) error {
    ctx, cancel := context.WithTimeout(context.Background(), timeout)
    defer cancel()
    return srv.Shutdown(ctx)
}
```

#### Client Signal Interception & Clean Teardown — `cmd/client/main.go`
```go
func main() {
    config.SetupLogger(true)
    ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
    defer stop()

    defer inspectorServer.Close() // Closes :4040 web dashboard

    err := client.RetryWithBackoff(ctx, bCfg, "tunnel-client", func() error {
        // Connected & streaming traffic...
        return nil
    })
    slog.Info("client gracefully stopped.")
}
```

---

### 5. 🏛️ Where It Sits in Architecture

```text
Server Teardown:
cmd/server/main.go
  └─> lifecycle.WaitForSignal() (traps SIGINT/SIGTERM)
  └─> lifecycle.ShutdownHTTP()   (drains in-flight HTTP requests)
  └─> Double Ctrl+C -> os.Exit(1) (emergency force kill)

Client Teardown:
cmd/client/main.go
  └─> signal.NotifyContext() (traps Ctrl+C into ctx)
  └─> RetryWithBackoff()     (wakes instantly via <-ctx.Done())
  └─> session.Close()        (alerts server to enter grace period)
  └─> inspectorServer.Close()(frees port :4040 cleanly)
```

---

## 🏆 Grand Master Map: End-to-End Request Journey

Here is how all 10 days work together when a visitor requests a page through the tunnel:

```text
[ Public Visitor Browser ]
 │ GET /checkout
 │ Host: rahul.tunnel.dev:8080
 ▼
[ Port :8080 Public HTTP Listener ]
 ▼
[ Day 10: Graceful Lifecycle Manager ]
 │ Drains requests during restart
 ▼
[ Day 8: Panic Recovery Middleware ]
 │ Keeps a panic from killing the server
 ▼
[ Day 9: ResponseWriterWrapper ]
 │ Measures status, latency, and bytes
 ▼
[ Day 4: Subdomain Router ]
 │ Extracts subdomain: "rahul"
 ▼
[ Days 4 + 6: Registry + Grace Period ]
 │ Finds Rahul's active Yamux session
 ▼
[ Day 8: Stream Semaphore ]
 │ Enforces concurrency limit (max 100)
 ▼
[ Day 5: Reverse Proxy (DialContext) ]
 │ Calls session.OpenStream()
 ▼
════════════════════════════════════════
 ONE TCP CONNECTION: Port :9000
 Day 1: created • Day 2: authenticated
════════════════════════════════════════
 ▼
[ Day 3: Yamux Client on Rahul's Laptop ]
 │ Accepts the virtual stream
 ▼
[ Day 7: Inspector Ring Buffer ]
 │ Copies bytes for replay at :4040
 ▼
[ Day 5: Local Forwarder ]
 │ Dials localhost:3000 and bridges bytes
 ▼
[ Rahul's Local Web App ]
 │ Runs at http://localhost:3000
 │ Returns the checkout response
 ▼
 Response returns through the tunnel!
```

---
*Created as part of the Go-Ngrok Master Pair-Programming Journey.*
