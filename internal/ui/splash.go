package ui

import (
	"math/rand/v2"
	"strings"
	"unicode/utf8"
)

var quotes = []string{
	"They named a meeting room after her.\nI got fired in it.",
	"His obituary says he touched millions.\nLegal says we can't confirm a number.",
	"We buried the monolith last spring.\nThe bastard still sends invoices.",
	"We restored the company from tape.\nHR had to fire us all over again.",
	"The ransom note came with a sample.\nIt's our only copy of the baby photos.",
	"The hackers sent us a server inventory.\nWe're trying to hire the bastards.",
	"My manager called me irreplaceable.\nThe model is named after me.",
	"We cloned the founder's voice.\nNow he can fire you in 38 languages.",
	"I still wake up at 03:17.\nThe company went under in June.",
	"The postmortem is open to everyone.\nThe defendant will join shortly.",
	"We trained AI on our best engineers.\nIt wants a raise and root access.",
	"We automated the entire department.\nThe farewell email was the first test.",
	"We finally achieved work-life balance.\nThere's nothing left on either side.",
	"The smart fridge still orders his beer.\nNobody has the heart to reset it.",
	"They sold the company for $80 million.\nWe got to keep the fucking hoodies.",
	"Your memories are safe with us.\nPlease select a pricing plan.",
	"Our burnout survey takes 45 minutes.\nPlease complete it in your own time.",
	"We gave the agent a team of its own.\nIt hasn't written code since.",
	"Our chatbot learned empathy from HR.\nIt wishes you well in your search.",
	"My car still asks if I'm going to work.\nIt's been eight months.",
	"Your right to be forgotten is important.\nSign in with Google to continue.",
	"Your account has been deleted.\nSee you on your birthday.",
	"We take your privacy seriously.\nYou wouldn't believe what it went for.",
	"We hired a consultant to cut costs.\nMy salary covered his first week.",
	"We put a human in the loop.\nNow we have someone to sue.",
	"We value your work-life balance.\nWhich half can you live without?",
	"Fuck around and find out.\nNow available as a managed service.",
	"The CEO took a $1 salary.\nWe took a fucking hint.",
	"Our AI doesn't discriminate.\nIt fucked over the entire department.",
	"We have a flat hierarchy.\nEveryone gets fucked by the same guy.",
	"Your mental health matters to us.\nPlease log it under unpaid leave.",
	"We eat our own dog food.\nThat's why we acquired a hospital.",
	"The codebase is a piece of shit.\nUnfortunately, it's profitable.",
	"We hired a Chief Happiness Officer.\nShe's on antidepressants.",
	"Congratulations on your promotion.\nThe salary is backward compatible.",
	"We fucked up in production.\nMarketing calls it early access.",
	"The company gave me stock options.\nMostly the option to go fuck myself.",
	"We replaced therapy with a Slack bot.\nIt requested a transfer.",
	"We don't do layoffs anymore.\nWe let the return-to-office policy work.",
}

// RandomQuote picks a splash quote.
func RandomQuote() string { return quotes[rand.IntN(len(quotes))] }

// drawSplash centres the name and a quote in the text area of height h.
func drawSplash(s Screen, w, h int, quote string) {
	lines := append([]string{"  hiss  ", ""}, strings.Split(quote, "\n")...)
	top := max((h-len(lines))/2, 0)
	for i, l := range lines {
		style := styleDim
		if i == 0 {
			style = styleMenu.Bold(true) // the name on a box background, like box titles
		}
		putString(s, max((w-utf8.RuneCountInString(l))/2, 0), top+i, l, style)
	}
}
