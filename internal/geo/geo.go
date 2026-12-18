package geo

import (
	"errors"
	"fmt"
	"net"
	"strings"

	"github.com/oschwald/maxminddb-golang"
)

type Locator interface {
	Lookup(ip string) string
}

type GeoIP struct {
	reader *maxminddb.Reader
}

type record struct {
	Country struct {
		Names map[string]string `maxminddb:"names"`
	} `maxminddb:"country"`
	Subdivisions []struct {
		Names map[string]string `maxminddb:"names"`
	} `maxminddb:"subdivisions"`
	City struct {
		Names map[string]string `maxminddb:"names"`
	} `maxminddb:"city"`
}

func Open(path string) (*GeoIP, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("geoip database path is empty")
	}
	reader, err := maxminddb.Open(path)
	if err != nil {
		return nil, err
	}
	return &GeoIP{reader: reader}, nil
}

func (g *GeoIP) Close() error {
	if g == nil || g.reader == nil {
		return nil
	}
	return g.reader.Close()
}

func (g *GeoIP) Lookup(ip string) string {
	if g == nil || g.reader == nil {
		return ""
	}
	parsed := net.ParseIP(strings.TrimSpace(ip))
	if parsed == nil {
		return ""
	}
	var rec record
	if err := g.reader.Lookup(parsed, &rec); err != nil {
		return ""
	}
	parts := make([]string, 0, 3)
	add := func(names map[string]string) {
		name := pickName(names)
		if name == "" {
			return
		}
		for _, existing := range parts {
			if existing == name {
				return
			}
		}
		parts = append(parts, name)
	}
	add(rec.Country.Names)
	if len(rec.Subdivisions) > 0 {
		add(rec.Subdivisions[0].Names)
	}
	add(rec.City.Names)
	if len(parts) > 3 {
		parts = parts[:3]
	}
	return fmt.Sprintf("%s", strings.Join(parts, " · "))
}

func pickName(names map[string]string) string {
	for _, lang := range []string{"zh-CN", "zh-TW", "en"} {
		if v := strings.TrimSpace(names[lang]); v != "" {
			return v
		}
	}
	return ""
}
