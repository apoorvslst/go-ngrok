// user lambi subdomain nahi likhna chahta Woh chahta hai ki ek baar environment variable set kar de (TUNNEL_SERVER, TUNNEL_TOKEN), 
// aur fir sirf tunnel http 3000 likhe rather than ki tunnel http 3000 --server myvps.xyz:9000 --token tun_live_998877
/*Lekin agar kisi din use temporarily kisi alag server par test karna ho aur woh --server localhost:9000 flag pass kare, toh CLI Flag ko Environment Variable se zyada priority milni chahiye!

Isko Config Precedence Pyramid bolte hain (Highest to Lowest):

CLI Flag (e.g. --server, --token) -> Highest priority
Environment Variable (e.g. TUNNEL_SERVER, TUNNEL_TOKEN)
Default Value (e.g. "localhost:9000") -> Lowest priority*/
package config

import "os"

const(
	DefaultServerAddr = "localhost:9000"
	DefaultAuthToken  = "dev-secret-token"
	DefaultInspector = ":4040"
)
// Clientconfig holds all runtime setting for tunnel CLI Client
type ClientConfig struct{
	ServerAddr string
	Token      string
	LocalPort  int
	Subdomain  string
	HostHeader string
	BasicAuth  string
	Inspector  string
}
// resolveValue applies priority ----- flag > .env setup > default fallback 

func resolveValue(flagVal string,envKey string,defaultVal string)string{
	if flagVal != "" && flagVal != defaultVal{
		return flagVal
	}
	if envVal := os.Getenv(envKey);envVal != ""{
		return envVal
	}
	if flagVal != ""{
		return flagVal
	}
	return defaultVal	
 }

 func LoadClientConfig(flagServer,flagToken string,flagPort int,flagSubdomain,flagHostHeader, flagBasicAuth, flagInspector string) ClientConfig{
	return ClientConfig{
		ServerAddr: resolveValue(flagServer, "TUNNEL_SERVER", DefaultServerAddr),
		Token:      resolveValue(flagToken, "TUNNEL_TOKEN", DefaultAuthToken),
		LocalPort:  flagPort,
		Subdomain:  resolveValue(flagSubdomain, "TUNNEL_SUBDOMAIN", ""),
		HostHeader: resolveValue(flagHostHeader, "TUNNEL_HOST_HEADER", ""),
		BasicAuth:  resolveValue(flagBasicAuth, "TUNNEL_BASIC_AUTH", ""),
		Inspector:  resolveValue(flagInspector, "TUNNEL_INSPECTOR", DefaultInspector),

	}
 }