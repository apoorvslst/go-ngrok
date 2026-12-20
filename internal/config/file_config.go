
/*Real ngrok mein tum roz --token tun_live_... type nahi karte. Ek baar chalate ho:

```bash
tunnel config add-authtoken tun_live_abc123 
```

Aur yeh token tumhare home directory mein (~/.tunnel.yaml) permanently save ho jata hai! Uske baad sirf tunnel http 3000 likhne se woh token automatically load ho jata hai.

Ab hamari 4-Layer Config Precedence Pyramid complete hogi:

CLI Flag (--token) -> Highest
Environment Variable (TUNNEL_TOKEN)
Config File (~/.tunnel.yaml)
Defaults -> Lowest
Sabse Important Security Detail (0600 File Permissions):

Linux/macOS par jab tum koi file banate ho:

0644: File owner read/write kar sakta hai, aur machine ka koi bhi doosra user read kar sakta hai!
0600: Sirf file owner (u+rw) read aur write kar sakta hai — baaki sab ke liye zero access! Kyunki ~/.tunnel.yaml mein tumhara private API token hota hai, ise hamesha 0600 permission se save karna chahiye (bilkul ~/.ssh/id_rsa ki tarah).*/

package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)
// UserConfig stores user settings stored in ~/.tunnel.yaml.
type UserConfig struct{
	AuthToken string
	Server 	  string
}
//  we are setting up DefaultConfigPath where our tunnel.yaml will be saved
func DefaultConfigPath()(string,error){
	home,err := os.UserHomeDir()
	if err!=nil{
		return "",fmt.Errorf("failed to find home dir:%w",err)
	}
	return filepath.Join(home,".tunnel.yaml"),nil
}

// this function LoadUserConfig reads key: value settings from disk . Missing files returns empty config (not error)
func LoadUserConfig(path string)(UserConfig,error){
	var cfg UserConfig
	data,err := os.ReadFile(path)
	if err!=nil{  // file exist na karna is not error it must return config
		if os.IsNotExist(err){
			return cfg,nil
		}
		return cfg,err
	}
	for _,line := range strings.Split(string(data),"\n"){
		line:= strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		// Notice SplitN(..., 2) instead of Split! Kyu? Agar server: localhost:9000 mein do : hon, toh normal Split use 3 pieces mein tod dega (server, localhost, 9000) aur value toot jayegi! SplitN(..., 2) sirf pehle : par split karta hai, so val poora "localhost:9000" rehta hai!
		parts := strings.SplitN(line,":",2)
		if len(parts)!=2{
			continue
		}
		key := strings.TrimSpace(parts[0])
		val := strings.Trim(strings.TrimSpace(parts[1]),`"'`)

		switch key {
		case "authtoken":
			cfg.AuthToken = val
		case "server":
			cfg.Server = val
		}
	}
	return cfg, nil
}
// SaveUserConfig writes settings safely with owner-only (0600) permissions.
func SaveUserConfig(path string, cfg UserConfig) error {
	var sb strings.Builder
	if cfg.AuthToken != "" {
		sb.WriteString("authtoken: " + cfg.AuthToken + "\n")
	}
	if cfg.Server != "" {
		sb.WriteString("server: " + cfg.Server + "\n")
	}
	// 
	return os.WriteFile(path, []byte(sb.String()), 0600)
}