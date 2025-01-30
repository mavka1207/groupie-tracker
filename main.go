package main

import (
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"sort"
	"strings"
	"time"
)

type Group struct {
	ID         int      `json:"id"`
	Name       string   `json:"name"`
	Image      string   `json:"image"`
	Members    []string `json:"members"`
	Creation   int      `json:"creationDate"`
	FirstAlbum string   `json:"firstAlbum"`
}

type Relation struct {
	ID             int                 `json:"id"`
	DatesLocations map[string][]string `json:"datesLocations"`
}

type Location struct {
	ID        int      `json:"id"`
	Locations []string `json:"locations"`
	Dates     string   `json:"dates"`
}

type Dates struct {
	ID    int      `json:"id"`
	Dates []string `json:"dates"`
}

type Details struct {
	Artist       Group
	Relation     Relation
	Locations    Location
	FirstConcert string
	LastConcert  string
	SearchQuery  string
	NumCountries string
}

const (
	ArtistURL   = "https://groupietrackers.herokuapp.com/api/artists"
	LocationURL = "https://groupietrackers.herokuapp.com/api/locations"
	DateURL     = "https://groupietrackers.herokuapp.com/api/dates"
	RelationURL = "https://groupietrackers.herokuapp.com/api/relation"
)

func generatehomeHandler(w http.ResponseWriter) {
	//fetch all groups
	groups, err := FetchGroups()
	if err != nil {
		log.Printf("Error fetching data from API: %v", err)
		http.Error(w, "Error 500: Error fetching data from API", http.StatusInternalServerError)
		return
	}

	//prepare data for rendering
	data := struct {
		Groups      []Group
		SearchQuery string
	}{
		Groups:      groups,
		SearchQuery: "", // Set to an empty string for the home page
	}

	//render the template
	tmpl, err := template.ParseFiles("templates/index.html", "templates/header.html", "templates/footer.html")
	if err != nil {
		log.Printf("Error parsing templates: %v", err)
		http.Error(w, "Error 500: Template not found", http.StatusInternalServerError)
		return
	}

	if err := tmpl.Execute(w, data); err != nil {
		log.Printf("Error executing template: %v", err)
	}
}

func generateDetailsHandler(w http.ResponseWriter, r *http.Request) {
	// Get and validate ID parameter
	idParam := r.URL.Query().Get("id")
	if idParam == "" {
		http.Error(w, "Error 400: Missing ID parameter", http.StatusBadRequest)
		return
	}
	// Fetch artist details
	artistURL := fmt.Sprintf("%s/%s", ArtistURL, idParam)
	artistResp, err := http.Get(artistURL)
	if err != nil {
		http.Error(w, "Error 500: Error fetching artist details", http.StatusInternalServerError) // only works when API is down
		return
	}
	defer artistResp.Body.Close()
	var artist Group
	if err := json.NewDecoder(artistResp.Body).Decode(&artist); err != nil {
		http.Error(w, "Error 500: Error decoding artist data", http.StatusInternalServerError)
		return
	}
	// Check if artist was found
	if artist.ID == 0 {
		http.Error(w, "Error 404: Artist not found", http.StatusNotFound)
		return
	}

	// Fetch relations
	relationsURL := fmt.Sprintf("%s/%s", RelationURL, idParam)
	relationsResp, err := http.Get(relationsURL)
	if err != nil {
		http.Error(w, "Error 500: Error fetching relations", http.StatusInternalServerError)
		return
	}
	defer relationsResp.Body.Close()

	var relation Relation
	if err := json.NewDecoder(relationsResp.Body).Decode(&relation); err != nil {
		http.Error(w, "Error 500: Error decoding relations data", http.StatusInternalServerError)
		return
	}

	// Fetch locations
	locationsURL := fmt.Sprintf("%s/%s", LocationURL, idParam)
	locationsResp, err := http.Get(locationsURL)
	if err != nil {
		http.Error(w, "Error 500: Error fetching locations", http.StatusInternalServerError)
		return
	}
	defer locationsResp.Body.Close()

	var location Location
	if err := json.NewDecoder(locationsResp.Body).Decode(&location); err != nil {
		http.Error(w, "Error 500: Error decoding locations data", http.StatusInternalServerError)
		return
	}

	// Fetch dates
	datesURL := fmt.Sprintf("%s/%s", DateURL, idParam)
	datesResp, err := http.Get(datesURL)
	if err != nil {
		http.Error(w, "Error 500: Error fetching dates", http.StatusInternalServerError)
		return
	}
	defer datesResp.Body.Close()

	var dates Dates
	if err := json.NewDecoder(datesResp.Body).Decode(&dates); err != nil {
		http.Error(w, "Error 500: Error decoding dates data", http.StatusInternalServerError)
		return
	}

	// Find first and last concert dates
	firstConcert, lastConcert, err := findFirstAndLastConcert(dates.Dates)
	if err != nil {
		http.Error(w, fmt.Sprintf("Error 500: %v", err), http.StatusInternalServerError)
		return
	}

	// Find amount of countries
	amountCountries, err := findAmountCountries(location.Locations)
	if err != nil {
		http.Error(w, fmt.Sprintf("Error 500: %v", err), http.StatusInternalServerError)
		return
	}

	// Transform location names
	formattedLocations := make(map[string][]string)
	for loc, dates := range relation.DatesLocations {
		formattedLocations[getLocation(loc)] = dates
	}
	relation.DatesLocations = formattedLocations

	// Combine data and render the details template
	data := Details{
		Artist:       artist,
		Relation:     relation,
		Locations:    location,
		FirstConcert: firstConcert,
		LastConcert:  lastConcert,
		SearchQuery:  r.URL.Query().Get("q"), // Include the search query
		NumCountries: amountCountries,
	}

	//render the template
	tmpl, err := template.ParseFiles("templates/details.html", "templates/header.html", "templates/footer.html")
	if err != nil {
		http.Error(w, "Error 404: Template not found", http.StatusNotFound)
		return
	}

	if err := tmpl.Execute(w, data); err != nil {
		log.Printf("Error executing template: %v", err)
	}
}

func searchHandler(w http.ResponseWriter, r *http.Request) {
	// Extract the search query from the URL
	query := r.URL.Query().Get("q")
	query = strings.ToLower(query) // Make the search case-insensitive
	// Fetch the list of groups (artists)
	groups, err := FetchGroups()
	if err != nil {
		http.Error(w, "Error fetching artists", http.StatusInternalServerError)
		return
	}
	// Filter artists based on the search query
	var results []Group
	for _, artist := range groups {
		if strings.Contains(strings.ToLower(artist.Name), query) {
			results = append(results, artist)
		}
	}
	if len(results) == 0 {
		log.Printf("No artists found for query: %s", query)

	}
	// Render the search results template
	data := struct {
		Groups      []Group
		SearchQuery string
	}{
		Groups:      results,
		SearchQuery: query,
	}

	// Render the search results template
	tmpl, err := template.ParseFiles("templates/search.html", "templates/header.html", "templates/footer.html")
	if err != nil {
		log.Printf("Error parsing templates: %v", err)
		http.Error(w, "Error 404: Template not found", http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusOK)
	if err := tmpl.Execute(w, data); err != nil {
		log.Printf("Error executing template: %v", err)
		http.Error(w, "Error rendering search results", http.StatusInternalServerError)
	}
}

// Handler for unknown routes
func defaultHandler(w http.ResponseWriter) {
	tmpl, err := template.ParseFiles("templates/error.html", "templates/header.html", "templates/footer.html")
	if err != nil {
		http.Error(w, "Error 500: Error loading error page", http.StatusInternalServerError)
		return
	}
	if err := tmpl.Execute(w, nil); err != nil {
		log.Printf("Error rendering 404 template: %v", err)
	}
}

// Fetch all groups from the API
func FetchGroups() ([]Group, error) {
	resp, err := http.Get(ArtistURL)
	if err != nil {
		return nil, fmt.Errorf("error fetching artists: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API returned status: %d", resp.StatusCode)
	}
	var groups []Group
	if err := json.NewDecoder(resp.Body).Decode(&groups); err != nil {
		return nil, fmt.Errorf("error decoding response: %v", err)
	}
	return groups, nil
}

func getLocation(rawLocation string) string {
	parts := strings.Split(rawLocation, "-")
	var result []string
	for _, part := range parts {
		if part == "usa" {
			result = append(result, "USA")
			continue
		}
		if part == "uk" {
			result = append(result, "UK")
			continue
		}
		words := strings.Split(part, "_")
		for i, word := range words {
			if len(word) > 0 {
				words[i] = strings.ToUpper(word[:1]) + strings.ToLower(word[1:])
			}
		}
		result = append(result, strings.Join(words, " "))
	}
	return strings.Join(result, ", ")
}

// returns the number of unique countries in the given list of locations.
func findAmountCountries(locations []string) (string, error) {

	var countries []string

	// Iterate over locations and extract the country
	for _, location := range locations {
		match := false
		parts := strings.Split(location, "-")
		if len(parts) != 2 {
			return "", fmt.Errorf("invalid location format")
		}
		ctry := parts[1]
		// Check if the country is already in the list
		for _, country := range countries {
			if ctry == country {
				match = true
			}
		}
		if !match {
			countries = append(countries, ctry)
		}
	}
	return fmt.Sprintf("%d", len(countries)), nil
}

// Find the first and last concert dates from the given list of dates.
func findFirstAndLastConcert(dates []string) (string, string, error) {

	// Parse dates into time.Time format
	var parsedDates []time.Time
	for _, dateStr := range dates {
		// Remove any prefixes like "*"
		dateStr = strings.TrimPrefix(dateStr, "*")
		// Parse the date (assuming the format is "02-01-2006")
		parsedDate, err := time.Parse("02-01-2006", dateStr)
		if err != nil {
			return "", "", fmt.Errorf("invalid date format: %v", err)
		}
		parsedDates = append(parsedDates, parsedDate)
	}
	// Sort dates
	sort.Slice(parsedDates, func(i, j int) bool {
		return parsedDates[i].Before(parsedDates[j])
	})
	// Convert back to string format
	first := parsedDates[0].Format("02-01-2006")
	last := parsedDates[len(parsedDates)-1].Format("02-01-2006")

	return first, last, nil
}

func main() {
    http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
        if r.URL.Path == "/details" {
            generateDetailsHandler(w, r)
        } else if r.URL.Path == "/search" {
            searchHandler(w, r)
        } else if r.URL.Path == "/" {
            generatehomeHandler(w)
        } else {
            defaultHandler(w)
        }
    })
    http.Handle("/static/", http.FileServer(http.Dir(".")))
    // Start the server
    fmt.Println("Server is running on http://localhost:8080")
    if err := http.ListenAndServe(":8080", nil); err != nil {
        log.Fatal("Error starting server:", err)
    }
}
