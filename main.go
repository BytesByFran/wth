package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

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

const geocodingURL = "http://api.openweathermap.org/geo/1.0/direct?q=%s&limit=5&appid=%s"
const weatherURL = "http://api.openweathermap.org/data/2.5/weather?lat=%f&lon=%f&appid=%s&units=metric"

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

func initConfig() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return errors.New("Error getting home directory: " + err.Error())
	}

	configDir := filepath.Join(home, ".config", "wth")
	if err = os.MkdirAll(configDir, 0755); err != nil {
		return errors.New("Error creating config directory: " + err.Error())
	}

	configFilePath = filepath.Join(configDir, "cities.json")
	return nil
}

func main() {
	if err := initConfig(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	args := os.Args[1:]
	if len(args) == 0 {
		cities := getCities()
		if cities == nil {
			fmt.Fprintln(os.Stderr, "Error: No cities found in the configuration file")
			fmt.Fprintln(os.Stderr, "Use 'wth add <city1,city2,...> [countryISO]' to add cities to the list")
			return
		}

		var c chan Weather = make(chan Weather, len(cities))
		for _, city := range cities {
			go getWeather(city, c)
		}
		for range len(cities) {
			weather := <-c
			showWeather(weather)
		}
		close(c)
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
		g := make(chan Geocoding, len(names))
		addCities(names, countryISO, g)
		return
	}
	if mode == "remove" {
		names := strings.Split(args[1], ",")
		removeCities(names)
		return
	}
}

func getGeocoding(city string, countryISO string, g chan Geocoding) {
	cityLocation, err := getGeocodingData(city, countryISO)
	if err != nil {
		fmt.Printf("Error getting geocoding data for city '%s': %s\n", city, err)
	}
	g <- cityLocation
}

func getCities() []Geocoding {
	data, err := os.ReadFile(configFilePath)
	if err != nil {
		fmt.Println("Error reading cities file:", err)
		return nil
	}

	var cities []Geocoding
	err = json.Unmarshal(data, &cities)
	if err != nil {
		fmt.Println("Error decoding cities data:", err)
		return nil
	}
	return cities
}

func removeCities(names []string) {
	data, err := os.ReadFile(configFilePath)
	if err != nil {
		fmt.Println("Error reading cities file:", err)
		return
	}

	var oldCities []Geocoding
	err = json.Unmarshal(data, &oldCities)
	if err != nil {
		fmt.Println("Error decoding cities data:", err)
		return
	}

	var newCities []Geocoding
	for _, city := range oldCities {
		if !slices.Contains(names, city.Name) {
			newCities = append(newCities, city)
		}

	}

	data, err = json.MarshalIndent(newCities, "", "  ")
	if err != nil {
		fmt.Println("Error encoding cities data:", err)
		return
	}
	if err = os.WriteFile(configFilePath, data, 0644); err != nil {
		fmt.Println("Error writing cities file:", err)
	}
}

func removeAllCities() {
	if err := os.Remove(configFilePath); err != nil && !os.IsNotExist(err) {
		fmt.Println("Error removing cities file:", err)
	}
}

func addCities(names []string, countryISO string, g chan Geocoding) {
	data, err := os.ReadFile(configFilePath)
	if err != nil && !os.IsNotExist(err) {
		fmt.Println("Error reading cities file:", err)
		return
	}

	var oldCities []Geocoding
	if len(data) > 0 {
		if err = json.Unmarshal(data, &oldCities); err != nil {
			fmt.Println("Error decoding cities data:", err)
			return
		}
	}

	var oldCitiesNames []string
	for _, oldCity := range oldCities {
		oldCitiesNames = append(oldCitiesNames, oldCity.Name)
	}

	var newNames []string
	for _, name := range names {
		if slices.Contains(oldCitiesNames, name) {
			newNames = append(newNames, name)
		} else {
			newNames = append(newNames, name)
		}
	}

	fmt.Printf("Adding %d new cities...\n", len(newNames))

	var newCities []Geocoding
	for _, newCity := range newNames {
		go getGeocoding(newCity, countryISO, g)
	}
	for range len(newNames) {
		city := <-g
		newCities = append(newCities, city)
	}

	allCities := append(oldCities, newCities...)

	data, err = json.MarshalIndent(allCities, "", "  ")
	if err != nil {
		fmt.Println("Error encoding cities data:", err)
		return
	}
	if err = os.WriteFile(configFilePath, data, 0644); err != nil {
		fmt.Println("Error writing cities file:", err)
	}
}

func getWeather(city Geocoding, c chan<- Weather) {
	weather, err := getWeatherData(city)
	if err != nil {
		fmt.Printf("Error getting weather data for city '%s': %s\n", city.Name, err)
	}
	c <- weather
}

func getGeocodingData(city, countryISO string) (Geocoding, error) {
	var geocoding Geocoding

	url := fmt.Sprintf(geocodingURL, city, apiKey)
	resp, err := http.Get(url)
	if err != nil {
		return geocoding, errors.New("Error fetching geocoding data")
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return geocoding, errors.New("Error fetching geocoding data: " + resp.Status)
	}

	result, err := parseGeocodingResponse(resp.Body)
	if err != nil {
		return geocoding, errors.New("Error parsing geocoding response")
	}

	if len(result) == 0 {
		return geocoding, errors.New("No geocoding data found for the specified city")
	}
	if len(result) == 1 {
		return result[0], nil
	}

	if countryISO != "" {
		geocoding, err = getUniqueCityWithCountry(city, countryISO, result)
	} else {
		geocoding, err = getUniqueCity(city, result)
	}
	if err != nil {
		return geocoding, errors.New("Error finding unique city in geocoding results")
	}

	return geocoding, nil
}

func parseGeocodingResponse(body io.Reader) ([]Geocoding, error) {
	var geocoding []Geocoding
	err := json.NewDecoder(body).Decode(&geocoding)
	if err != nil {
		fmt.Println("Error decoding geocoding response:", err)
		return geocoding, errors.New("Error decoding geocoding response")
	}

	return geocoding, nil
}

func getUniqueCity(name string, geocoding []Geocoding) (Geocoding, error) {
	for _, g := range geocoding {
		if g.Name == name {
			return g, nil
		}
	}
	return Geocoding{}, errors.New("No unique city found with the specified name")
}

func getUniqueCityWithCountry(name string, countryISO string, geocoding []Geocoding) (Geocoding, error) {
	for _, g := range geocoding {
		if g.Name == name && g.Country == countryISO {
			return g, nil
		}
	}
	return Geocoding{}, errors.New("No unique city found with the specified name and country")
}

func getWeatherData(cityLocation Geocoding) (weather Weather, err error) {
	url := fmt.Sprintf(weatherURL, cityLocation.Lat, cityLocation.Lon, apiKey)
	resp, err := http.Get(url)
	if err != nil {
		fmt.Println("Error fetching weather data:", err)
		return
	}
	defer resp.Body.Close()
	result, err := parseWeatherResponse(resp.Body)
	if err != nil {
		fmt.Println("Error parsing weather response:", err)
		return
	}

	return result, nil
}

func parseWeatherResponse(body io.Reader) (Weather, error) {
	var weather Weather
	err := json.NewDecoder(body).Decode(&weather)
	if err != nil {
		fmt.Println("Error decoding weather response:", err)
		return weather, errors.New("Error decoding weather response")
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
