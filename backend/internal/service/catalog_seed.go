package service

import "github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"

// seedPlan - plan z cenami (w groszach/centach) w PLN, EUR i USD; 0 = brak
// planu w danej walucie.
type seedPlan struct {
	id, name      string
	cycle         domain.BillingCycle
	pln, eur, usd int64
}

type seedEntry struct {
	id, name, website, category string
	plans                       []seedPlan
}

// catalogSeed - początkowa zawartość katalogu (ceny sprawdzone 1.12.2026).
// Administrator aktualizuje ceny w panelu, korzystając z cen referencyjnych
// z Pricing API.
var catalogSeed = []seedEntry{
	{"netflix", "Netflix", "netflix.com", "streaming", []seedPlan{
		{"basic", "Podstawowy", domain.Monthly, 3300, 0, 0},
		{"standard-ads", "Standard z reklamami", domain.Monthly, 0, 499, 799},
		{"standard", "Standard", domain.Monthly, 4900, 1399, 1799},
		{"premium", "Premium", domain.Monthly, 6700, 1999, 2499}}},
	{"disney-plus", "Disney+", "disneyplus.com", "streaming", []seedPlan{
		{"standard", "Standard", domain.Monthly, 3799, 999, 1599},
		{"premium", "Premium", domain.Monthly, 5999, 1399, 1899}}},
	{"max", "HBO Max", "max.com", "streaming", []seedPlan{
		{"standard", "Standard", domain.Monthly, 2999, 0, 1699},
		{"premium", "Premium", domain.Monthly, 3999, 0, 2099}}},
	{"amazon-prime", "Amazon Prime", "amazon.pl/prime", "streaming", []seedPlan{
		{"monthly", "Miesięczny", domain.Monthly, 1099, 899, 1499},
		{"yearly", "Roczny", domain.Yearly, 4900, 8990, 13900}}},
	{"youtube-premium", "YouTube Premium", "youtube.com/premium", "streaming", []seedPlan{
		{"individual", "Indywidualny", domain.Monthly, 2599, 1299, 1399},
		{"family", "Rodzinny", domain.Monthly, 4799, 2399, 2299},
		{"student", "Studencki", domain.Monthly, 1399, 699, 799}}},
	{"spotify", "Spotify Premium", "spotify.com", "music", []seedPlan{
		{"individual", "Individual", domain.Monthly, 2399, 1099, 1199},
		{"duo", "Duo", domain.Monthly, 3099, 1499, 1699},
		{"family", "Family", domain.Monthly, 3799, 1799, 1999},
		{"student", "Student", domain.Monthly, 1199, 599, 599}}},
	{"apple-music", "Apple Music", "music.apple.com", "music", []seedPlan{
		{"individual", "Indywidualny", domain.Monthly, 2199, 1099, 1099},
		{"family", "Rodzinny", domain.Monthly, 3399, 1699, 1699}}},
	{"microsoft-365", "Microsoft 365", "microsoft365.com", "software", []seedPlan{
		{"personal", "Personal", domain.Yearly, 42999, 9900, 9999},
		{"family", "Family", domain.Yearly, 53999, 12900, 12999}}},
	{"chatgpt", "ChatGPT", "chatgpt.com", "software", []seedPlan{
		{"plus", "Plus", domain.Monthly, 0, 2300, 2000},
		{"pro", "Pro", domain.Monthly, 0, 22900, 20000}}},
	{"canva", "Canva Pro", "canva.com", "software", []seedPlan{
		{"pro", "Pro", domain.Yearly, 49900, 11000, 12000}}},
	{"jetbrains", "JetBrains All Products", "jetbrains.com", "software", []seedPlan{
		{"all-products", "All Products Pack", domain.Yearly, 0, 28900, 28900}}},
	{"icloud", "iCloud+", "icloud.com", "cloud", []seedPlan{
		{"50gb", "50 GB", domain.Monthly, 499, 99, 99},
		{"200gb", "200 GB", domain.Monthly, 1499, 299, 299},
		{"2tb", "2 TB", domain.Monthly, 4999, 999, 999}}},
	{"google-one", "Google One", "one.google.com", "cloud", []seedPlan{
		{"100gb", "100 GB", domain.Monthly, 899, 199, 199},
		{"2tb", "2 TB", domain.Monthly, 4699, 999, 999}}},
	{"xbox-game-pass", "Xbox Game Pass", "xbox.com/game-pass", "gaming", []seedPlan{
		{"core", "Core", domain.Monthly, 3999, 699, 999},
		{"standard", "Standard", domain.Monthly, 6999, 1299, 1499},
		{"ultimate", "Ultimate", domain.Monthly, 12999, 2699, 2999}}},
	{"playstation-plus", "PlayStation Plus", "playstation.com", "gaming", []seedPlan{
		{"essential", "Essential", domain.Yearly, 27900, 7199, 7999},
		{"extra", "Extra", domain.Yearly, 48900, 12599, 13499},
		{"premium", "Premium", domain.Yearly, 58900, 15199, 15999}}},
	{"duolingo", "Duolingo Super", "duolingo.com", "education", []seedPlan{
		{"super", "Super", domain.Yearly, 34999, 8399, 8399}}},
	{"storytel", "Storytel", "storytel.com", "education", []seedPlan{
		{"standard", "Standard", domain.Monthly, 3990, 0, 0},
		{"unlimited", "Unlimited", domain.Monthly, 4990, 0, 0}}},
}
