#C/C++ mein agar tum Windows par baithe ho aur Linux/Mac binary banani ho, toh tumhe Linux VM, cross-compilers, aur system headers chahiye hote hain. Go mein pura toolchain pure Go mein likha hai! Tum apne Windows laptop par sirf 2 environment variables (GOOS aur GOARCH) change karke 5 second mein Windows, Linux VPS, aur Mac Apple Silicon ke standalone binaries compile kar sakte ho.
#Linker Flags (-ldflags) Ka Matlab:
#-s: Symbol table strip kar deta hai (binary size ~25% chhota ho jata hai).
#-w: DWARF debug info hata deta hai (aur size kam hota hai).
#-X github.com/apoorvslst/go-ngrok/cmd/client/cli.Version=1.0.0: Compile time par seedha hamare cli.Version variable ki value inject kar deta hai! 

$ErrorActionPreference = "Stop"

Write-Host "Building Go-Ngrok binaries for all platforms..." -ForegroundColor Cyan

New-Item -ItemType Directory -Force -Path "bin" | Out-Null

$Version = "v1.0.0"
$LdFlags = "-s -w -X github.com/apoorvslst/go-ngrok/cmd/client/cli.Version=$Version"

# 1. Windows AMD64
Write-Host "Compiling Windows AMD64 binaries..."
$env:GOOS = "windows"; $env:GOARCH = "amd64"
go build -ldflags $LdFlags -o bin/tunnel-windows-amd64.exe ./cmd/client
go build -ldflags "-s -w" -o bin/tunneld-windows-amd64.exe ./cmd/server

# 2. Linux AMD64 (Cloud VPS)
Write-Host "Compiling Linux AMD64 binaries..."
$env:GOOS = "linux"; $env:GOARCH = "amd64"
go build -ldflags $LdFlags -o bin/tunnel-linux-amd64 ./cmd/client
go build -ldflags "-s -w" -o bin/tunneld-linux-amd64 ./cmd/server

# 3. Linux ARM64 (AWS Graviton / Raspberry Pi)
Write-Host "Compiling Linux ARM64 binaries..."
$env:GOOS = "linux"; $env:GOARCH = "arm64"
go build -ldflags $LdFlags -o bin/tunnel-linux-arm64 ./cmd/client

# 4. macOS ARM64 (Apple Silicon M1/M2/M3/M4)
Write-Host "Compiling macOS ARM64 binary..."
$env:GOOS = "darwin"; $env:GOARCH = "arm64"
go build -ldflags $LdFlags -o bin/tunnel-darwin-arm64 ./cmd/client

# Reset env vars back to Windows default
Remove-Item Env:GOOS -ErrorAction SilentlyContinue
Remove-Item Env:GOARCH -ErrorAction SilentlyContinue

Write-Host "All binaries built successfully in bin/" -ForegroundColor Green