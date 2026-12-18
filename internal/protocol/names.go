package protocol

import (
	"crypto/rand" // Cryptographically secure random number generator
	"fmt"
	"math/big"
)

var (
	adjectives = []string{
		"swift", "bold", "happy", "clever", "quiet",
		"brave", "calm", "eager", "bright", "crisp",
	}
	nouns = []string{
		"otter", "falcon", "tiger", "panda", "badger",
		"dolphin", "fox", "lynx", "hawk", "wolf",
	}
)

// randomIndex returns a cryptographically random integer in [0, max).
func randomIndex(max int) int {
	n, err := rand.Int(rand.Reader, big.NewInt(int64(max)))
	if err != nil {
		return 0
	}
	return int(n.Int64())
}

// GenerateRandomSubdomain creates a memorable Heroku/Docker-style subdomain
// such as "clever-falcon-42" guaranteed to match ^[a-z0-9-]{3,30}$.
func GenerateRandomSubdomain() string {
	adj := adjectives[randomIndex(len(adjectives))]
	noun := nouns[randomIndex(len(nouns))]
	num := 10 + randomIndex(90) // Two-digit suffix: 10..99
	return fmt.Sprintf("%s-%s-%d", adj, noun, num)
}
