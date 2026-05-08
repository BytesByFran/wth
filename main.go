package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
)

var conditionIcons = map[string]string{
	"Thunderstorm": "⛈",
	"Drizzle":      "🌦",
	"Rain":         "🌧",
	"Snow":         "❄️",
	"Mist":         "🌫",
	"Smoke":        "🌫",
	"Haze":         "🌫",
	"Dust":         "🌫",
	"Fog":          "🌫",
	"Sand":         "🌫",
	"Ash":          "🌫",
	"Squall":       "💨",
	"Tornado":      "🌪",
	"Clear":        "☀️",
	"Clouds":       "☁️",
}

var apiKey = os.Getenv("OPENWEATHERMAP_API_KEY")
var httpClient = &http.Client{Timeout: 10 * time.Second}

const geocodingURL = "https://api.openweathermap.org/geo/1.0/direct?q=%s&limit=5&appid=%s"
const weatherURL = "https://api.openweathermap.org/data/2.5/weather?lat=%f&lon=%f&appid=%s&units=metric"

var configFilePath string

type Geocoding struct {
	Name    string  `json:"name"`
	Lat     float64 `json:"lat"`
	Lon     float64 `json:"lon"`
	Country string  `json:"country"`
}
type WeatherMain struct {
	Temp      float64 `json:"temp"`
	FeelsLike float64 `json:"feels_like"`
	TempMin   float64 `json:"temp_min"`
	TempMax   float64 `json:"temp_max"`
	Humidity  int     `json:"humidity"`
}
type WeatherWind struct {
	Speed float64 `json:"speed"`
	Deg   int     `json:"deg"`
}
type WeatherConditions struct {
	Main        string `json:"main"`
	Description string `json:"description"`
}

type Weather struct {
	Name    string              `json:"name"`
	Main    WeatherMain         `json:"main"`
	Wind    WeatherWind         `json:"wind"`
	Weather []WeatherConditions `json:"weather"`
}

type indexedWeather struct {
	idx     int
	weather Weather
}

type geocodingResult struct {
	geocoding Geocoding
	err       error
}

func initConfig() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("getting home directory: %w", err)
	}

	configDir := filepath.Join(home, ".config", "wth")
	if err = os.MkdirAll(configDir, 0755); err != nil {
		return fmt.Errorf("creating config directory: %w", err)
	}

	configFilePath = filepath.Join(configDir, "cities.json")
	return nil
}

func main() {
	if apiKey == "" {
		fmt.Fprintln(os.Stderr, "Error: OPENWEATHERMAP_API_KEY environment variable not set")
		return
	}

	if err := initConfig(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	args := os.Args[1:]
	if len(args) == 0 {
		cities := getCities()
		if len(cities) == 0 {
			fmt.Fprintln(os.Stderr, "Error: No cities found in the configuration file")
			fmt.Fprintln(os.Stderr, "Use 'wth add <city1,city2,...> [countryISO]' to add cities to the list")
			return
		}

		results := make([]Weather, len(cities))
		c := make(chan indexedWeather, len(cities))
		for i, city := range cities {
			go func(i int, city Geocoding) {
				w, err := getWeatherData(city)
				if err != nil {
					fmt.Printf("Error getting weather data for city '%s': %s\n", city.Name, err)
				}
				c <- indexedWeather{i, w}
			}(i, city)
		}
		for range len(cities) {
			iw := <-c
			results[iw.idx] = iw.weather
		}
		for _, w := range results {
			if w.Name != "" {
				showWeather(w)
			}
		}
		return
	}

	mode := args[0]
	if !slices.Contains([]string{"add", "remove", "remove-all"}, mode) {
		fmt.Fprintln(os.Stderr, "Error: Invalid mode. Use 'add' or 'remove' or 'remove-all'")
		return
	}
	if mode == "remove-all" {
		fmt.Println("Removing all cities from the list...")
		removeAllCities()
		return
	}

	if len(args) < 2 {
		fmt.Fprintln(os.Stderr, "Error: No city name provided for add/remove operation")
		return
	}
	var countryISO string
	if len(args) == 3 {
		countryISO = args[2]
	}

	if mode == "add" {
		names := strings.Split(args[1], ",")
		if err := addCities(names, countryISO); err != nil {
			fmt.Fprintf(os.Stderr, "Error adding cities: %s\n", err)
		}
		return
	}
	if mode == "remove" {
		names := strings.Split(args[1], ",")
		if err := removeCities(names, countryISO); err != nil {
			fmt.Fprintf(os.Stderr, "Error removing cities: %s\n", err)
		}
		return
	}
}

func getGeocoding(city string, countryISO string, g chan geocodingResult) {
	cityLocation, err := getGeocodingData(city, countryISO)
	if err != nil {
		fmt.Printf("Error getting geocoding data for city '%s': %s\n", city, err)
		g <- geocodingResult{err: err}
		return
	}
	g <- geocodingResult{geocoding: cityLocation}
}

func getCities() []Geocoding {
	data, err := os.ReadFile(configFilePath)
	if err != nil {
		if !os.IsNotExist(err) {
			fmt.Println("Error reading cities file:", err)
		}
		return nil
	}

	var cities []Geocoding
	if err = json.Unmarshal(data, &cities); err != nil {
		fmt.Println("Error decoding cities data:", err)
		return nil
	}
	return cities
}

func removeCities(names []string, countryISO string) error {
	fmt.Printf("Removing cities: %s\n", strings.Join(names, ", "))

	data, err := os.ReadFile(configFilePath)
	if err != nil {
		return fmt.Errorf("reading cities file: %w", err)
	}

	var oldCities []Geocoding
	if err = json.Unmarshal(data, &oldCities); err != nil {
		return fmt.Errorf("decoding cities data: %w", err)
	}

	var newCities []Geocoding
	for _, city := range oldCities {
		nameMatch := slices.ContainsFunc(names, func(n string) bool {
			return strings.EqualFold(city.Name, n)
		})
		countryMatch := countryISO == "" || strings.EqualFold(city.Country, countryISO)
		if !(nameMatch && countryMatch) {
			newCities = append(newCities, city)
		}
	}
	fmt.Printf("Removing %d cities...\n", len(oldCities)-len(newCities))

	data, err = json.MarshalIndent(newCities, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding cities data: %w", err)
	}
	if err = os.WriteFile(configFilePath, data, 0644); err != nil {
		return fmt.Errorf("writing cities file: %w", err)
	}
	return nil
}

func removeAllCities() {
	if err := os.Remove(configFilePath); err != nil && !os.IsNotExist(err) {
		fmt.Println("Error removing cities file:", err)
	}
}

func addCities(names []string, countryISO string) error {
	data, err := os.ReadFile(configFilePath)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("reading cities file: %w", err)
	}

	var oldCities []Geocoding
	if len(data) > 0 {
		if err = json.Unmarshal(data, &oldCities); err != nil {
			return fmt.Errorf("decoding cities data: %w", err)
		}
	}

	var newNames []string
	for _, name := range names {
		alreadyExists := slices.ContainsFunc(oldCities, func(c Geocoding) bool {
			return strings.EqualFold(c.Name, name) && (countryISO == "" || strings.EqualFold(c.Country, countryISO))
		})
		if !alreadyExists {
			newNames = append(newNames, name)
		}
	}

	if len(newNames) == 0 {
		fmt.Println("All cities already in the list.")
		return nil
	}

	fmt.Printf("Adding %d new cities...\n", len(newNames))

	g := make(chan geocodingResult, len(newNames))
	for _, newCity := range newNames {
		go getGeocoding(newCity, countryISO, g)
	}

	var newCities []Geocoding
	for range len(newNames) {
		result := <-g
		if result.err == nil {
			newCities = append(newCities, result.geocoding)
		}
	}

	if len(newCities) == 0 {
		return nil
	}

	allCities := append(oldCities, newCities...)
	data, err = json.MarshalIndent(allCities, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding cities data: %w", err)
	}
	if err = os.WriteFile(configFilePath, data, 0644); err != nil {
		return fmt.Errorf("writing cities file: %w", err)
	}
	return nil
}

func getGeocodingData(city, countryISO string) (Geocoding, error) {
	query := city
	if countryISO != "" {
		query = city + "," + countryISO
	}

	url := fmt.Sprintf(geocodingURL, query, apiKey)
	resp, err := httpClient.Get(url)
	if err != nil {
		return Geocoding{}, fmt.Errorf("fetching geocoding data: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return Geocoding{}, fmt.Errorf("fetching geocoding data: %s", resp.Status)
	}

	result, err := parseGeocodingResponse(resp.Body)
	if err != nil {
		return Geocoding{}, fmt.Errorf("parsing geocoding response: %w", err)
	}

	if len(result) == 0 {
		return Geocoding{}, fmt.Errorf("no geocoding data found for city %q", city)
	}
	if len(result) == 1 {
		if countryISO != "" && result[0].Country != countryISO {
			return Geocoding{}, fmt.Errorf("no geocoding data found for city %q in country %q", city, countryISO)
		}
		return result[0], nil
	}

	var geocoding Geocoding
	if countryISO != "" {
		geocoding, err = getUniqueCityWithCountry(city, countryISO, result)
	} else {
		geocoding, err = getUniqueCity(city, result)
	}
	if err != nil {
		return Geocoding{}, fmt.Errorf("finding unique city in geocoding results: %w", err)
	}

	return geocoding, nil
}

func parseGeocodingResponse(body io.Reader) ([]Geocoding, error) {
	var geocoding []Geocoding
	if err := json.NewDecoder(body).Decode(&geocoding); err != nil {
		return nil, fmt.Errorf("decoding geocoding response: %w", err)
	}
	return geocoding, nil
}

func getUniqueCity(name string, geocoding []Geocoding) (Geocoding, error) {
	for _, g := range geocoding {
		if strings.EqualFold(g.Name, name) {
			return g, nil
		}
	}
	return Geocoding{}, fmt.Errorf("no unique city found with name %q", name)
}

func getUniqueCityWithCountry(name string, countryISO string, geocoding []Geocoding) (Geocoding, error) {
	for _, g := range geocoding {
		if strings.EqualFold(g.Name, name) && strings.EqualFold(g.Country, countryISO) {
			return g, nil
		}
	}
	return Geocoding{}, fmt.Errorf("no unique city found with name %q and country %q", name, countryISO)
}

func getWeatherData(cityLocation Geocoding) (Weather, error) {
	url := fmt.Sprintf(weatherURL, cityLocation.Lat, cityLocation.Lon, apiKey)
	resp, err := httpClient.Get(url)
	if err != nil {
		return Weather{}, fmt.Errorf("fetching weather data: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return Weather{}, fmt.Errorf("fetching weather data: %s", resp.Status)
	}

	result, err := parseWeatherResponse(resp.Body)
	if err != nil {
		return Weather{}, fmt.Errorf("parsing weather response: %w", err)
	}

	return result, nil
}

func parseWeatherResponse(body io.Reader) (Weather, error) {
	var weather Weather
	if err := json.NewDecoder(body).Decode(&weather); err != nil {
		return Weather{}, fmt.Errorf("decoding weather response: %w", err)
	}
	return weather, nil
}

func tempColor(temp float64) lipgloss.Color {
	switch {
	case temp < 0:
		return lipgloss.Color("#1a1aff")
	case temp < 10:
		return lipgloss.Color("#4da6ff")
	case temp < 20:
		return lipgloss.Color("#00d4d4")
	case temp < 25:
		return lipgloss.Color("#00cc66")
	case temp < 30:
		return lipgloss.Color("#ffd700")
	case temp < 35:
		return lipgloss.Color("#ff8c00")
	default:
		return lipgloss.Color("#ff2200")
	}
}

func showWeather(weather Weather) {
	color := tempColor(weather.Main.Temp)

	border := lipgloss.NewStyle().
		BorderStyle(lipgloss.RoundedBorder()).
		BorderForeground(color).
		Padding(0, 1)

	title := lipgloss.NewStyle().
		Bold(true).
		Foreground(color).
		Render(weather.Name)

	label := lipgloss.NewStyle().Foreground(lipgloss.Color("#888888"))
	value := lipgloss.NewStyle().Foreground(color).Bold(true)

	var conditions []string
	for _, c := range weather.Weather {
		icon := conditionIcons[c.Main]
		conditions = append(conditions, icon+" "+c.Main+" — "+c.Description)
	}

	content := fmt.Sprintf(
		"%s\n\n%s %s\n%s %s\n%s %s\n%s %s\n%s %s\n%s %s\n%s %s\n%s %s",
		title,
		label.Render("Condition:    "), value.Render(strings.Join(conditions, ", ")),
		label.Render("Temperature:  "), value.Render(fmt.Sprintf("%.1f°C", weather.Main.Temp)),
		label.Render("Feels like:   "), value.Render(fmt.Sprintf("%.1f°C", weather.Main.FeelsLike)),
		label.Render("Min:          "), value.Render(fmt.Sprintf("%.1f°C", weather.Main.TempMin)),
		label.Render("Max:          "), value.Render(fmt.Sprintf("%.1f°C", weather.Main.TempMax)),
		label.Render("Humidity:     "), value.Render(fmt.Sprintf("%d%%", weather.Main.Humidity)),
		label.Render("Wind speed:   "), value.Render(fmt.Sprintf("%.1f m/s", weather.Wind.Speed)),
		label.Render("Wind dir:     "), value.Render(fmt.Sprintf("%d°", weather.Wind.Deg)),
	)

	fmt.Println(border.Render(content))
}
