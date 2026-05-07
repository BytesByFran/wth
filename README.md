# wth

![demo](.github/assets/screenshot.png)

A minimal CLI weather tool built as a Go learning project. Run `wth` and get the current weather for all your saved cities — temperature, humidity, wind, and conditions, color-coded by how hot (or cold) it actually is.

## Requirements

- Go 1.21+
- An [OpenWeatherMap](https://openweathermap.org/api) API key (free tier works)

## Installation

```sh
go install github.com/BytesByFran/wth@latest
```

## Configuration

`wth` reads your API key from the environment. Add this to your shell config (`~/.zshrc`, `~/.bashrc`, etc.):

```sh
export OPENWEATHERMAP_API_KEY="your_api_key_here"
```

Then reload your shell:

```sh
source ~/.zshrc  # or ~/.bashrc
```

City data is stored at `~/.config/wth/cities.json`.

## Usage

```sh
# Show weather for all saved cities
wth

# Add one or more cities
wth add "Buenos Aires"
wth add "London,Paris,Tokyo"

# Add a city and disambiguate by country (ISO 3166-1 alpha-2)
wth add Springfield US

# Remove one or more cities
wth remove London
wth remove "London,Paris"

# Remove all cities
wth remove-all
```

## License

MIT
