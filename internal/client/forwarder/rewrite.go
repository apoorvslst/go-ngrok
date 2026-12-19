/*Socho tumne apna React/Vite app localhost:5173 par chalaya aur go-ngrok se expose kiya: http://demo.tunnel.dev:8080 -> localhost:5173

Jab koi visitor browser mein http://demo.tunnel.dev:8080 kholta hai, browser raw HTTP request mein yeh header bhejta hai:

http
GET / HTTP/1.1
Host: demo.tunnel.dev:8080
User-Agent: Chrome/120.0

Yeh request Yamux stream se tumhare laptop par localhost:5173 (Vite dev server) ke paas pahunchti hai. Vite ka security check (jo DNS Rebinding Attack rokne ke liye hota hai) dekhta hai:

"Main toh localhost:5173 par chal raha hoon, is request ke Host header mein demo.tunnel.dev kyu likha hai?"
Vite turant request block kar deta hai: 403 Forbidden: Invalid Host Header!
Solution: Host Header Rewriting (--host-header)
Hum Host header ko rewrite karke localhost:5173 kar dete hain, taaki Vite ko lage request locally aayi hai.
Original public domain (demo.tunnel.dev) ko X-Forwarded-Host header mein save kar dete hain, taaki agar backend ko kabhi public URL banana ho (jaise OAuth callback URL), toh use asli domain pata rahe.*/

package forwarder

import(
	"bufio"
	"io"
	"log/slog"
	"net"
	"net/http"
)
func RewriteRequestHost(req *http.Request,hostOverride string){  // request aa jaye bs
	if hostOverride == "" || req == nil {
		return
	}
	// apan apne host body ko alag se set kar rhe h 
	originalHost := req.Host
	req.Host = hostOverride
	/*Go ke net/http package mein ek bohot famous trap hai: jab tum req.Write(localConn) call karte ho, Go req.Header["Host"] ko ignore karta hai 
	aur sirf req.Host field ko wire par likhta hai!
    Agar tum sirf req.Header.Set("Host", ...) likhte aur req.Host update nahi karte, toh wire par
    purana demo.tunnel.dev hi jata aur
    Vite phir bhi 403 deta. Hum dono set kar rahe hain taaki req.Write() aur koi bhi downstream header inspector dono ko updated host mile*/
	req.Header.Set("Host",hostOverride)

	if originalHost != "" && req.Header.Get("X-Forwarded-Host") == "" {
		req.Header.Set("X-Forwarded-Host", originalHost)
	}
}

func ForwardWithHostRewrite(stream net.Conn,localAddr string,hostOverride string){
	defer stream.Close()
	//1.local application se TCP  connect karte chalo
	localConn,err := net.Dial("tcp",localAddr)
	if err!=nil {
		slog.Error("local app unreachable","local_addr",localAddr,"err",err)
	
	//HTTP protocol ke raw rules ke hisab se string bhejni padti hai:
	/*Status line: HTTP/1.1 502 Bad Gateway\r\n
Header: Content-Type: text/plain\r\n
Blank line (headers khatam hone ka signal): \r\n
Body: "Local application at localhost:5173 is not reachable..."*/ 
	raw502 := "HTTP/1.1 502 Bad Gateway\r\nContent-Type: text/plain\r\n\r\nLocal application at " + localAddr + " is not reachable. Is it running?\n"
		_, _ = stream.Write([]byte(raw502))
		return
	}
	defer localConn.Close()

		// 2. Agar hostOverride empty hai, seedha zero-copy bidirectional pipe chalao
	if hostOverride == "" {
		rawBidirectionalCopy(stream, localConn, stream)
		return
	}
	//3. Stream se HTTP request parse karo
	reader := bufio.NewReader(stream)
	req,err := http.ReadRequest(reader)
	if err!=nil{
		if err!= io.EOF{
			slog.Error("failed to read HTTP request for host rewrite","err",err)
		}
		return 
	}
	// 4. Host header rewrite karo
	RewriteRequestHost(req, hostOverride)

		// 5. Modified HTTP request local app ko wire par write 
	if err := req.Write(localConn); err != nil {
		slog.Error("failed to write rewritten request to local app", "err", err)
		return
	}
		// 6. Bidirectional piping (normal HTTP response + WebSocket upgrades dono handle honge!)
	rawBidirectionalCopy(stream, localConn, reader)
}

/*rawBidirectionalCopy(stream, localConn, reader) (Why reader, not stream?):
Jab http.ReadRequest(reader) chalta hai, bufio.Reader efficiency ke liye stream se ek chunk (e.g. 4KB) advance mein read karke apne internal buffer mein rakh leta hai.
Agar yeh WebSocket upgrade request thi aur browser ne agla frame jaldi bhej diya, toh woh bytes reader ke buffer mein pade honge!
Agar humne stream directly pass kiya hota, toh woh buffered bytes gayab (lost) ho jate. reader pass karne se pehle buffer drain hota hai aur fir automatically stream se aage read hota hai.
Aur one-way io.Copy(stream, localConn) ki jagah rawBidirectionalCopy use karne se WebSocket HMR frames dono directions mein smoothly travel karte hain!
*/