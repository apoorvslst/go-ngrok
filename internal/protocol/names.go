/*Jab developer --subdomain flag nahi deta (bas tunnel http 3000 chalata hai), toh server ko ek random subdomain assign karna hota hai:

Agar hum random hex/UUID dein (8a3f91b2), toh developer ke liye bolna ya test karna mushkil hota hai.
Isliye Docker/Heroku/ngrok style memorable names generate karte hain: swift-otter-42, clever-falcon-87.
Security Tip (crypto/rand vs math/rand): Hum crypto/rand use karte hain taaki subdomains predictable na hon (koi guess na kar sake ki agla random subdomain kya aane wala hai).
Regex Rule (^[a-z0-9-]{3,30}$): Hamare Day 2 ke RFC 1123 validator se pass hone ke liye naam lowercase letters, digits, aur hyphens mein hona chahiye aur length 30 se kam rehni chahiye.*/

package protocol 
import (
	"crypto/rand"
	"fmt"
	"math/big"
)

var adjectives =[] string{
	"deadly","powerful","killer","predator","master",
}

var nouns = [] string {
	"tiger","shark","lion","jaguar","panther",
}
// this generates crypto graphically secure number in index [0,max)
func randomIndex(max int) int {
	n,err := rand.Int(rand.Reader,big.NewInt(int64(max))) // rand.reader reads secure bytes from OS's secure number generator and big.NewInt(int64(max)) sets upperbound 
	if err!=nil {
		return 0
	}
	return int(n.Int64())
}

//this func generates random subdomain name
func GenerateRandomSubdomain() string{
	adj:=adjectives[randomIndex(len(adjectives))]
	noun:= nouns[randomIndex(len(nouns))]
	num:= 10 + randomIndex(90) // 2 digit number between 10 t0 100
	return fmt.Sprintf("%s-%s-%d",adj,noun,num)
}