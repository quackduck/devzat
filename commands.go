package main

import (
	"fmt"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"math/rand"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/alecthomas/chroma"
	chromastyles "github.com/alecthomas/chroma/styles"
	"github.com/fatih/color"
	"github.com/jwalton/gchalk"
	"github.com/quackduck/term"
	"github.com/shurcooL/tictactoe"
)

type CMD struct {
	name     string
	run      func(line string, u *User)
	argsInfo string
	info     string
}

var (
	MainCMDs = []CMD{
		{"=`user`", dmCMD, "`msg`", "DM `user` with `msg`"}, // won't actually run, here just to show in docs
		{"users", usersCMD, "", "List users"},
		{"color", colorCMD, "`color`", "Change your name's color"},
		{"exit", exitCMD, "", "Leave the chat"},
		{"help", helpCMD, "", "Show help"},
		{"man", manCMD, "`cmd`", "Get help for a specific command"},
		{"emojis", emojisCMD, "", "See a list of emojis"},
		{"bell", bellCMD, "on|off|all", "ANSI bell on pings (on), never (off) or for every message (all)"},
		{"clear", clearCMD, "", "Clear the screen"},
		{"hang", hangCMD, "`char`|`word`", "Play hangman"}, // won't actually run, here just to show in docs
		{"tic", ticCMD, "`cell num`", "Play tic tac toe!"},
		{"devmonk", devmonkCMD, "", "Test your typing speed"},
		{"cd", cdCMD, "#`room`|`user`", "Join #room, DM user or run cd to see a list"}, // won't actually run, here just to show in docs
		{"tz", tzCMD, "`zone` [24h]", "Set your IANA timezone (like tz Asia/Dubai) and optionally set 24h"},
		{"nick", nickCMD, "`name`", "Change your username"},
		{"prompt", promptCMD, "`prompt`", "Change your prompt. Run `man prompt` for more info"},
		{"pronouns", pronounsCMD, "`@user`|`pronouns`", "Set your pronouns or get another user's"},
		{"theme", themeCMD, "`name`|list", "Change the syntax highlighting theme"},
		{"rest", commandsRestCMD, "", "Uncommon commands list"}}
	RestCMDs = []CMD{
		// {"people", peopleCMD, "", "See info about nice people who joined"},
		{"bio", bioCMD, "[`user`]", "Get a user's bio or set yours"},
		{"id", idCMD, "`user`", "Get a unique ID for a user (hashed key)"},
		{"admins", adminsCMD, "", "Print the ID (hashed key) for all admins"},
		{"eg-code", exampleCodeCMD, "[big]", "Example syntax-highlighted code"},
		{"lsbans", listBansCMD, "", "List banned IDs"},
		{"ban", banCMD, "`user` [`reason`] [`dur`]", "Ban <user> and optionally, with a reason or duration (admin)"},
		{"ban-id", banIdCMD, "`id` [`reason`] [`dur`]", "Ban user with <id> and optionally, with a reason or duration (admin)"},
		{"unban", unbanCMD, "IP|ID [dur]", "Unban a person (admin)"},
		{"mute", muteCMD, "`user`", "Mute <user> (admin)"},
		{"unmute", unmuteCMD, "`user`", "Unmute <user> (admin)"},
		{"kick", kickCMD, "`user`", "Kick <user> (admin)"},
		{"art", asciiArtCMD, "", "Show some panda art"},
		{"pwd", pwdCMD, "", "Show your current room"},
		//		{"sixel", sixelCMD, "<png url>", "Render an image in high quality"},
		{"shrug", shrugCMD, "", `¯\\\_(ツ)\_/¯`}, // won't actually run, here just to show in docs
		{"uname", unameCMD, "", "Show build info"},
		{"uptime", uptimeCMD, "", "Show server uptime"},
		{"8ball", eightBallCMD, "`question`", "Always tells the truth."},
		{"rmdir", rmdirCMD, "#`room`", "Remove an empty room"},
		{"logs", logsCMD, "[`lines`]", "Show server logs (admin)"},
		{"adduser", addUserCMD, "`username` `password`", "Register a user with a password (admin)"},
		{"removeuser", removeUserCMD, "`username`", "Remove a user registration (admin)"},
		{"listusers", listUsersCMD, "", "List registered users (admin)"},
		{"passwd", passwdCMD, "", "Change your own password"},
	}
	SecretCMDs = []CMD{
		{"ls", lsCMD, "???", "???"},
		{"cat", catCMD, "???", "???"},
		{"rm", rmCMD, "???", "???"},
		{"su", nickCMD, "???", "This is an alias of nick"},
		{"colour", colorCMD, "???", "This is an alias of color"}, // appease the british
		{":q", exitCMD, "", "This is an alias of exit"},          // appease the Vim user
		{":wq", exitCMD, "", "This is an alias of exit"},         // appease the Vim user, that wants to save
		{"neofetch", neofetchCMD, "???", "???"},                  //apease the Arch user (mostly)
	}

	unameCommit = ""
	unameTime   = ""
)

const (
	MaxRoomNameLen = 30
	MaxBioLen      = 300
)

func init() {
	MainCMDs = append(MainCMDs, CMD{"cmds", commandsCMD, "", "Show this message"}) // avoid initialization loop
}

// runCommands parses a line of raw input from a User and sends a message as
// required, running any commands the User may have called.
// It also accepts a boolean indicating if the line of input is from slack, in
// which case some commands will not be run (such as ./tz and ./exit)
func runCommands(msg Message) {
	msg.text = rmBadWords(msg.text)

	if msg.sender.IsMuted {
		msg.sender.writeln(NewMessage(msg.sender, msg.text))
		return
	}

	if msg.text == "" {
		return
	}
	defer protectFromPanic()
	currCmd := strings.Fields(msg.text)[0]
	if msg.sender.messaging != nil && currCmd != "=" && currCmd != "cd" && currCmd != "exit" && currCmd != "pwd" { // the commands allowed in a private dm room
		dmRoomCMD(msg.text, msg.sender)
		return
	}
	if strings.HasPrefix(msg.text, "=") && !msg.sender.isBridge {
		dmCMD(strings.TrimSpace(strings.TrimPrefix(msg.text, "=")), msg.sender)
		return
	}

	switch currCmd {
	case "hang":
		hangCMD(strings.TrimSpace(strings.TrimPrefix(msg.text, "hang")), msg.sender)
		return
	case "cd":
		cdCMD(strings.TrimSpace(strings.TrimPrefix(msg.text, "cd")), msg.sender)
		return
	case "shrug":
		shrugCMD(strings.TrimSpace(strings.TrimPrefix(msg.text, "shrug")), msg.sender)
		return
	case "mute":
		muteCMD(strings.TrimSpace(strings.TrimPrefix(msg.text, "mute")), msg.sender)
		return
	case "clear":
		if clear_if_rest_empty(strings.TrimSpace(strings.TrimPrefix(msg.text, "clear")), msg.sender) {
			return
		}
	case "adduser":
		addUserCMD(strings.TrimSpace(strings.TrimPrefix(msg.text, "adduser")), msg.sender)
		return
	case "removeuser":
		removeUserCMD(strings.TrimSpace(strings.TrimPrefix(msg.text, "removeuser")), msg.sender)
		return
	case "passwd":
		passwdCMD(strings.TrimSpace(strings.TrimPrefix(msg.text, "passwd")), msg.sender)
		return
	}

	if msg.sender.isBridge {
		msg.sender.room.broadcastNoBridges(msg)
	} else {
		msg.sender.room.broadcast(msg)
	}

	devbotChat(msg.sender.room, msg.text)

	args := strings.TrimSpace(strings.TrimPrefix(msg.text, currCmd))

	if runPluginCMDs(msg.sender, currCmd, args) {
		return
	}

	if cmd, ok := getCMD(currCmd); ok {
		if cmd.argsInfo != "" || args == "" {
			cmd.run(args, msg.sender)
		}
	}
}

func dmCMD(rest string, u *User) {
	restSplit := strings.Fields(rest)
	if len(restSplit) < 2 {
		u.writeln(NewDevbotMessage("You gotta have a message, mate"))
		return
	}
	peer, ok := findUserByName(u.room, restSplit[0])
	if !ok {
		u.writeln(NewDevbotMessage("No such person lol, who you wanna dm? (you might be in the wrong room)"))
		return
	}
	msg := strings.TrimSpace(strings.TrimPrefix(rest, restSplit[0]))
	u.writeln(NewPrivateMessage(peer, msg, true))
	if u == peer {
		devbotRespond(u.room, []string{"You must be really lonely, DMing yourself.",
			"Don't worry, I won't judge :wink:",
			"srsly?",
			"what an idiot"}, 30)
		return
	}
	peer.writeln(NewPrivateMessage(u, msg, false))
}

func hangCMD(rest string, u *User) {
	if len([]rune(rest)) > 1 {
		if !u.isBridge {
			u.writeln(NewMessage(u, "hang "+rest))
			u.writeln(NewDevbotMessage("(that word won't show dw)"))
		}
		hangGame = &hangman{rest, 15, " "} // default value of guesses so empty space is given away
		u.room.broadcast(NewDevbotMessage(u.Name + " has started a new game of Hangman! Guess letters with hang <letter>"))
		u.room.broadcast(NewDevbotMessage("```\n" + hangPrint(hangGame) + "\nTries: " + strconv.Itoa(hangGame.triesLeft) + "\n```"))
		return
	}
	if !u.isBridge {
		u.room.broadcast(NewMessage(u, "hang "+rest))
	}
	if strings.Trim(hangGame.word, hangGame.guesses) == "" {
		u.room.broadcast(NewDevbotMessage("The game has ended. Start a new game with hang <word>"))
		return
	}
	if len(rest) == 0 {
		u.room.broadcast(NewDevbotMessage("Start a new game with hang <word> or guess with hang <letter>"))
		return
	}
	if hangGame.triesLeft == 0 {
		u.room.broadcast(NewDevbotMessage("No more tries! The word was " + hangGame.word))
		return
	}
	if strings.Contains(hangGame.guesses, rest) {
		u.room.broadcast(NewDevbotMessage("You already guessed " + rest))
		return
	}
	hangGame.guesses += rest
	if !(strings.Contains(hangGame.word, rest)) {
		hangGame.triesLeft--
	}
	display := hangPrint(hangGame)
	u.room.broadcast(NewDevbotMessage("```\n" + display + "\nTries: " + strconv.Itoa(hangGame.triesLeft) + "\n```"))
	if strings.Trim(hangGame.word, hangGame.guesses) == "" {
		u.room.broadcast(NewDevbotMessage("You got it! The word was " + hangGame.word))
	} else if hangGame.triesLeft == 0 {
		u.room.broadcast(NewDevbotMessage("No more tries! The word was " + hangGame.word))
	}
}

func clearCMD(_ string, u *User) {
	u.term.Write([]byte("\033[H\033[2J"))
}

// If rest is empty, run the clear command and return true.
// Otherwise, return false.
func clear_if_rest_empty(rest string, u *User) bool {
	if rest == "" {
		clearCMD(rest, u)
		return true
	}
	return false
}

func usersCMD(_ string, u *User) {
	u.room.broadcast(NewNoSenderMessage(printUsersInRoom(u.room)))
}

func dmRoomCMD(line string, u *User) {
	u.writeln(NewPrivateMessage(u.messaging, line, true))
	if u == u.messaging {
		devbotRespond(u.room, []string{"You must be really lonely, DMing yourself.",
			"Don't worry, I won't judge :wink:",
			"srsly?",
			"what an idiot"}, 30)
		return
	}
	u.messaging.writeln(NewPrivateMessage(u, line, false))
}

// named devmonk at the request of a certain ced
func devmonkCMD(_ string, u *User) {
	sentences := []string{"I really want to go to work, but I am too sick to drive.", "The fence was confused about whether it was supposed to keep things in or keep things out.", "He found the end of the rainbow and was surprised at what he found there.", "He had concluded that pigs must be able to fly in Hog Heaven.", "I just wanted to tell you I could see the love you have for your child by the way you look at her.", "We will not allow you to bring your pet armadillo along.", "The father died during childbirth.", "I covered my friend in baby oil.", "Cursive writing is the best way to build a race track.", "My Mum tries to be cool by saying that she likes all the same things that I do.", "The sky is clear; the stars are twinkling.", "Flash photography is best used in full sunlight.", "The rusty nail stood erect, angled at a 45-degree angle, just waiting for the perfect barefoot to come along.", "People keep telling me \"orange\" but I still prefer \"pink\".", "Peanut butter and jelly caused the elderly lady to think about her past.", "She always had an interesting perspective on why the world must be flat.", "People who insist on picking their teeth with their elbows are so annoying!", "Joe discovered that traffic cones make excellent megaphones.", "They say people remember important moments in their life well, yet no one even remembers their own birth.", "Purple is the best city in the forest.", "The book is in front of the table.", "Everyone was curious about the large white blimp that appeared overnight.", "He wondered if she would appreciate his toenail collection.", "Situps are a terrible way to end your day.", "He barked orders at his daughters but they just stared back with amusement.", "She couldn't decide of the glass was half empty or half full so she drank it.", "It caught him off guard that space smelled of seared steak.", "There are few things better in life than a slice of pie.", "After exploring the abandoned building, he started to believe in ghosts.", "This is a Japanese doll.", "I've never seen a more beautiful brandy glass filled with wine.", "Don't piss in my garden and tell me you're trying to help my plants grow.", "She looked at the masterpiece hanging in the museum but all she could think is that her five-year-old could do better.", "Nobody loves a pig wearing lipstick.", "She always speaks to him in a loud voice.", "The teens wondered what was kept in the red shed on the far edge of the school grounds.", "I'll have you know I've written over fifty novels", "He didn't understand why the bird wanted to ride the bicycle.", "Potato wedges probably are not best for relationships.", "Baby wipes are made of chocolate stardust.", "Lucifer was surprised at the amount of life at Death Valley.", "She was too busy always talking about what she wanted to do to actually do any of it.", "The sudden rainstorm washed crocodiles into the ocean.", "I used to live in my neighbor's fishpond, but the aesthetic wasn't to my taste.", "He kept telling himself that one day it would all somehow make sense.", "The random sentence generator generated a random sentence about a random sentence.", "The reservoir water level continued to lower while we enjoyed our long shower.", "A song can make or ruin a person’s day if they let it get to them.", "He stomped on his fruit loops and thus became a cereal killer.", "I know many children ask for a pony, but I wanted a bicycle with rockets strapped to it."}
	text := sentences[rand.Intn(len(sentences))]
	u.writeln(NewDevbotMessage("Okay type this text: \n\n> " + text))
	u.term.SetPrompt("> ")
	defer u.formatPrompt()
	start := time.Now()
	line, err := u.term.ReadLine()
	if err == term.ErrPasteIndicator { // TODO: doesn't work for some reason?
		u.room.broadcast(NewDevbotMessage("SMH did you know that " + u.Name + " tried to cheat in a typing game?"))
		return
	}
	dur := time.Since(start)

	accuracy := 100.0
	// analyze correctness
	if line != text {
		wrongWords := 0
		correct := strings.Fields(line)
		test := strings.Fields(text)
		if len(correct) > len(test) {
			wrongWords += len(correct) - len(test)
			correct = correct[:len(test)]
		} else {
			wrongWords += len(test) - len(correct)
			test = test[:len(correct)]
		}
		for i := 0; i < len(correct); i++ {
			if correct[i] != test[i] {
				wrongWords++
			}
		}
		accuracy -= 100 * float64(wrongWords) / float64(len(test))
		if accuracy < 0.0 {
			accuracy = 0.0
		}
	}

	u.room.broadcast(NewDevbotMessage("Okay " + u.Name + ", you typed that in " + dur.Truncate(time.Second/10).String() + " so your speed is " +
		strconv.FormatFloat(
			float64(len(strings.Fields(text)))/dur.Minutes(), 'f', 1, 64,
		) + " wpm" + " with accuracy " + strconv.FormatFloat(accuracy, 'f', 1, 64) + "%",
	))
}

func ticCMD(rest string, u *User) {
	if rest == "" {
		u.room.broadcast(NewDevbotMessage("Starting a new game of Tic Tac Toe! The first player is always X."))
		u.room.broadcast(NewDevbotMessage("Play using tic <cell num>"))
		currentPlayer = tictactoe.X
		tttGame = new(tictactoe.Board)
		u.room.broadcast(NewDevbotMessage("```\n" + " 1 │ 2 │ 3\n───┼───┼───\n 4 │ 5 │ 6\n───┼───┼───\n 7 │ 8 │ 9\n" + "\n```"))
		return
	}
	m, err := strconv.Atoi(rest)
	if err != nil {
		u.room.broadcast(NewDevbotMessage("Make sure you're using a number lol"))
		return
	}
	if m < 1 || m > 9 {
		u.room.broadcast(NewDevbotMessage("Moves are numbers between 1 and 9!"))
		return
	}
	err = tttGame.Apply(tictactoe.Move(m-1), currentPlayer)
	if err != nil {
		u.room.broadcast(NewDevbotMessage(err.Error()))
		return
	}
	u.room.broadcast(NewDevbotMessage("```\n" + tttPrint(tttGame.Cells) + "\n```"))
	if currentPlayer == tictactoe.X {
		currentPlayer = tictactoe.O
	} else {
		currentPlayer = tictactoe.X
	}
	if !(tttGame.Condition() == tictactoe.NotEnd) {
		u.room.broadcast(NewDevbotMessage(tttGame.Condition().String()))
		currentPlayer = tictactoe.X
		tttGame = new(tictactoe.Board)
	}
}

func exitCMD(_ string, u *User) {
	u.close(u.Name + " has left the chat")
}

func bellCMD(rest string, u *User) {
	switch rest {
	case "off":
		u.Bell = false
		u.PingEverytime = false
		u.room.broadcast(NewNoSenderMessage("bell off (never)"))
	case "on":
		u.Bell = true
		u.PingEverytime = false
		u.room.broadcast(NewNoSenderMessage("bell on (pings)"))
	case "all":
		u.Bell = true
		u.PingEverytime = true
		u.room.broadcast(NewNoSenderMessage("bell all (every message)"))
	case "", "status":
		if u.PingEverytime {
			u.room.broadcast(NewNoSenderMessage("bell all (every message)"))
		} else if u.Bell {
			u.room.broadcast(NewNoSenderMessage("bell on (pings)"))
		} else { // bell is off
			u.room.broadcast(NewNoSenderMessage("bell off (never)"))
		}
	default:
		u.room.broadcast(NewDevbotMessage("your options are off, on and all"))
	}
}

func cdCMD(rest string, u *User) {
	defer u.formatPrompt()
	if u.messaging != nil {
		u.messaging = nil
		u.writeln(NewDevbotMessage("Left private chat"))
		if rest == "" || rest == ".." {
			return
		}
	}
	if rest == ".." { // cd back into the main room
		u.room.broadcast(NewMessage(u, "cd "+rest))
		if u.room != MainRoom {
			u.changeRoom(MainRoom)
		}
		return
	}
	if strings.HasPrefix(rest, "#") {
		u.room.broadcast(NewMessage(u, "cd "+rest))
		if len(rest) > MaxRoomNameLen {
			rest = rest[0:MaxRoomNameLen]
			u.room.broadcast(NewDevbotMessage("Room name lengths are limited, so I'm shortening it to " + rest + "."))
		}
		if v, ok := Rooms[rest]; ok {
			u.changeRoom(v)
		} else {
			Rooms[rest] = &Room{rest, make([]*User, 0, 10), sync.RWMutex{}}
			u.changeRoom(Rooms[rest])
		}
		return
	}
	if rest == "" {
		u.room.broadcast(NewMessage(u, "cd "+rest))
		type kv struct {
			roomName   string
			numOfUsers int
		}
		var ss []kv
		for k, v := range Rooms {
			ss = append(ss, kv{k, len(v.users)})
		}
		sort.Slice(ss, func(i, j int) bool {
			return ss[i].numOfUsers > ss[j].numOfUsers
		})
		roomsInfo := ""
		for _, kv := range ss {
			roomsInfo += Blue.Paint(kv.roomName) + ": " + printUsersInRoom(Rooms[kv.roomName]) + "  \n"
		}
		u.room.broadcast(NewNoSenderMessage("Rooms and users  \n" + strings.TrimSpace(roomsInfo)))
		return
	}
	name := strings.Fields(rest)[0]
	if len(name) == 0 {
		u.writeln(NewDevbotMessage("You think people have empty names?"))
		return
	}
	peer, ok := findUserByName(u.room, name)
	if !ok {
		u.writeln(NewDevbotMessage("No such person lol, who do you want to dm? (you might be in the wrong room)"))
		return
	}
	u.messaging = peer
	u.writeln(NewDevbotMessage("Now in DMs with " + peer.Name + ". To leave use cd .."))
}

func tzCMD(tzArg string, u *User) {
	defer u.formatPrompt()
	if tzArg == "" {
		u.Timezone.Location = nil
		u.room.broadcast(NewDevbotMessage("Enabled relative times!"))
		return
	}
	tzArgList := strings.Fields(tzArg)
	tz := tzArgList[0]
	switch strings.ToUpper(tz) {
	case "PST", "PDT":
		tz = "PST8PDT"
	case "CST", "CDT":
		tz = "CST6CDT"
	case "EST", "EDT":
		tz = "EST5EDT"
	case "MT":
		tz = "America/Phoenix"
	}
	var err error
	u.Timezone.Location, err = time.LoadLocation(tz)
	if err != nil {
		u.room.broadcast(NewDevbotMessage("Weird timezone you have there, use the format Continent/City, the usual US timezones (PST, PDT, EST, EDT...) or check nodatime.org/TimeZones!"))
		return
	}
	u.FormatTime24 = len(tzArgList) == 2 && tzArgList[1] == "24h"
	u.room.broadcast(NewDevbotMessage("Changed your timezone!"))
}

func bioCMD(line string, u *User) {
	if line == "" {
		u.writeln(NewDevbotMessage("Your current bio is:  \n> " + u.Bio))
		u.term.SetPrompt("> ")
		defer u.formatPrompt()
		for {
			input, err := u.term.ReadLine()
			if err != nil {
				return
			}
			input = strings.TrimSpace(input)
			if input != "" {
				if len(input) > MaxBioLen {
					u.writeln(NewDevbotMessage("Your bio is too long. It shouldn't be more than " + strconv.Itoa(MaxBioLen) + " characters."))
				}
				u.Bio = input
				// make sure it gets saved now so it stays even if the server crashes
				u.savePrefs() //nolint:errcheck // best effort
				return
			}
		}
	}
	target, ok := findUserByName(u.room, line)
	if !ok {
		u.room.broadcast(NewDevbotMessage("Who???"))
		return
	}
	u.room.broadcast(NewDevbotMessage(target.Bio))
}

func idCMD(line string, u *User) {
	victim, ok := findUserByName(u.room, line)
	if !ok {
		u.room.broadcast(NewDevbotMessage("User not found"))
		return
	}
	u.room.broadcast(NewDevbotMessage(victim.id))
}

func nickCMD(line string, u *User) {
	u.pickUsername(line) //nolint:errcheck // if reading input fails, the next repl will err out
}

func promptCMD(line string, u *User) {
	u.Prompt = line
	u.formatPrompt()
	if line == "" {
		u.writeln(NewDevbotMessage("(Your prompt is now empty. Did you mean to get more info about your prompt? Run `man prompt` for more info)"))
	}
}

func listBansCMD(_ string, u *User) {
	garbageCollectBans()
	msg := "Bans by ID:  \n"
	for i := 0; i < len(Bans); i++ {
		msg += Cyan.Cyan(strconv.Itoa(i+1)) + ". " + Bans[i].ID + " (" + Bans[i].Name + ")  \n"
	}
	u.room.broadcast(NewDevbotMessage(msg))
}

func unbanCMD(toUnban string, u *User) {
	if !auth(u) {
		u.room.broadcast(NewDevbotMessage("Not authorized"))
		return
	}

	if unbanIDorIP(toUnban) {
		u.room.broadcast(NewDevbotMessage("Unbanned person: " + toUnban))
		saveBans()
	} else {
		u.room.broadcast(NewDevbotMessage("I couldn't find that person"))
	}
}

// unbanIDorIP unbans an ID or an IP, but does NOT save bans to the bans file.
// It returns whether the person was found, and so, whether the bans slice was modified.
func unbanIDorIP(toUnban string) bool {
	for i := 0; i < len(Bans); i++ {
		if Bans[i].ID == toUnban || Bans[i].Addr == toUnban { // allow unbanning by either ID or IP
			// remove this ban
			Bans = append(Bans[:i], Bans[i+1:]...)
			saveBans()
			return true
		}
	}
	return false
}

func banCMD(line string, u *User) {
	split := strings.Split(line, " ")
	if len(split) == 0 {
		u.room.broadcast(NewDevbotMessage("Which user do you want to ban?"))
		return
	}
	var victim *User
	var ok bool
	bannedByDevbot := false
	banner := u.Name
	banReason := "" // Initial ban reason is an empty string

	if split[0] == "devbot" {
		u.room.broadcast(NewDevbotMessage("Do you really think you can ban me, puny human?"))
		victim = u // mwahahahaha - devbot
		banner = Devbot
		bannedByDevbot = true
	} else if !auth(u) {
		u.room.broadcast(NewDevbotMessage("Not authorized"))
		return
	} else if victim, ok = findUserByName(u.room, split[0]); !ok {
		u.room.broadcast(NewDevbotMessage("User not found"))
		return
	}

	if len(split) > 1 || bannedByDevbot {
		dur, err := time.ParseDuration("1m")
		if !bannedByDevbot {
			dur, err = time.ParseDuration(split[len(split)-1])
			if err != nil {
				split[len(split)-1] = "" // there's no duration so don't trim anything from the reason
			}
		}
		if len(split) > 2 {
			banReason = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(line, split[0]), split[len(split)-1]))
		}
		if err == nil { // there was a duration
			victim.banTemporarily(victim.Name+" has been banned by "+banner+" for "+dur.String()+" with Reason: "+banReason, dur)
			return
		}
	}
	victim.banForever(victim.Name + " has been banned by " + banner + " with Reason: " + banReason)
}

func banIdCMD(line string, u *User) {
	split := strings.Split(line, " ")
	if len(split) == 0 {
		u.room.broadcast(NewDevbotMessage("Which user do you want to ban?"))
		return
	}
	banReason := "" // Initial ban reason is an empty string

	id := split[0]
	id = strings.ToLower(id)
	s := ""
	for i := 0; i < len(id); i++ {
		if ('0' <= id[i] && id[i] <= '9') || ('a' <= id[i] && id[i] <= 'f') { // ascii printables only: '!' to '~'
			s += string(id[i])
		}
	}
	id = s

	if !auth(u) {
		u.room.broadcast(NewDevbotMessage("Not authorized"))
		return
	} else if len(id) != 64 {
		u.room.broadcast(NewDevbotMessage("Not a valid user ID"))
		return
	}

	for _, room := range Rooms {
		for _, user := range room.users {
			if user.id == id {
				u.room.broadcast(NewDevbotMessage(fmt.Sprintf("User with ID [%s] is online in room %s as %s", id, room.name, user.Name)))
				return
			}
		}
	}

	user := User{id: id, room: u.room}

	if len(split) > 1 {
		dur, err := time.ParseDuration(split[len(split)-1])
		if err != nil {
			split[len(split)-1] = "" // there's no duration so don't trim anything from the reason
		}
		if len(split) > 2 {
			banReason = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(line, split[0]), split[len(split)-1]))
		}
		if err == nil { // there was a duration
			user.banTemporarily("A user with id ["+id+"] has been banned by "+u.Name+" for "+dur.String()+" with Reason: "+banReason, dur)
			return
		}
	}
	user.banForever("A user with id [" + id + "] has been banned by " + u.Name + " with Reason: " + banReason)
}

func kickCMD(line string, u *User) {
	victim, ok := findUserByName(u.room, line)
	if !ok {
		if line == "devbot" {
			u.room.broadcast(NewDevbotMessage("You will pay for this"))
			u.close(u.Name + Red.Paint(" has been kicked by ") + Devbot)
		} else {
			u.room.broadcast(NewDevbotMessage("User not found"))
		}
		return
	}
	if !auth(u) && victim.id != u.id {
		u.room.broadcast(NewDevbotMessage("Not authorized"))
		return
	}
	victim.close(victim.Name + Red.Paint(" has been kicked by ") + u.Name)
}

func muteCMD(line string, u *User) {
	victim, ok := findUserByName(u.room, line)
	if !ok {
		u.room.broadcast(NewDevbotMessage("User not found"))
		return
	}
	if !auth(u) && victim.id != u.id {
		u.room.broadcast(NewDevbotMessage("Not authorized"))
		return
	}
	victim.IsMuted = true
}

func unmuteCMD(line string, u *User) {
	victim, ok := findUserByName(u.room, line)
	if !ok {
		u.room.broadcast(NewDevbotMessage("User not found"))
		return
	}
	if !auth(u) && victim.id != u.id {
		u.room.broadcast(NewDevbotMessage("Not authorized"))
		return
	}
	victim.IsMuted = false
}

func colorCMD(rest string, u *User) {
	if rest == "which" {
		u.room.broadcast(NewDevbotMessage(u.Color + " " + u.ColorBG))
	} else if err := u.changeColor(rest); err != nil {
		u.room.broadcast(NewDevbotMessage(err.Error()))
	}
}

func adminsCMD(_ string, u *User) {
	msg := "Admins by ID:  \n"
	i := 1
	for id, info := range Config.Admins {
		if len(id) > 10 {
			id = id[:10] + "..."
		}
		msg += Cyan.Cyan(strconv.Itoa(i)) + ". " + id + "\t" + info + "  \n"
		i++
	}
	u.room.broadcast(NewDevbotMessage(msg))
}

func helpCMD(_ string, u *User) {
	u.room.broadcast(NewNoSenderMessage(`Welcome to Devzat! Devzat is chat over SSH: github.com/quackduck/devzat  
Because there's SSH apps on all platforms, even on mobile, you can join from anywhere.

Run cmds to see a list of commands.

Interesting features:
* Rooms! Run cd to see all rooms and use cd #foo to join a new room.
* Markdown support! Tables, headers, italics and everything. Just use \\n in place of newlines.
* Code syntax highlighting. Use Markdown fences to send code. Run eg-code to see an example.
* Direct messages! Send a quick DM using =user <msg> or stay in DMs by running cd @user.
* Timezone support, use tz Continent/City to set your timezone.
* Built in Tic Tac Toe and Hangman! Run tic or hang <word> to start new games.
* Emoji replacements! \:rocket\: => :rocket: (like on Slack and Discord)

For replacing newlines, I often use https\://bulkseotools.com/add-remove-line-breaks.php.

Join the Devzat discord server: https://discord.gg/yERQNTBbD5

Made by Ishan Goel with feature ideas from friends.  
Thanks to Caleb Denio for lending his server!`))
}

func catCMD(line string, u *User) {
	if line == "" {
		u.room.broadcast(NewDevbotMessage("usage: cat [-benstuv] [file ...]"))
	} else if line == "README.md" {
		helpCMD(line, u)
	} else {
		u.room.broadcast(NewDevbotMessage("cat: " + line + ": Permission denied"))
	}
}

func rmCMD(line string, u *User) {
	if line == "" {
		u.room.broadcast(NewNoSenderMessage(`usage: rm [-f | -i] [-dPRrvW] file ...
unlink file`))
	} else {
		u.room.broadcast(NewDevbotMessage("rm: " + line + ": Permission denied, sucker"))
	}
}

func exampleCodeCMD(line string, u *User) {
	if line == "big" {
		u.room.broadcast(NewDevbotMessage("```go\npackage main\n\nimport \"fmt\"\n\nfunc sum(nums ...int) {\n    fmt.Print(nums, \" \")\n    total := 0\n    for _, num := range nums {\n        total += num\n    }\n    fmt.Println(total)\n}\n\nfunc main() {\n\n    sum(1, 2)\n    sum(1, 2, 3)\n\n    nums := []int{1, 2, 3, 4}\n    sum(nums...)\n}\n```"))
		return
	}
	u.room.broadcast(NewDevbotMessage("\n```go\npackage main\nimport \"fmt\"\nfunc main() {\n   fmt.Println(\"Example!\")\n}\n```"))
}

func init() { // add Matt Gleich's blackbird theme from https://github.com/blackbirdtheme/vscode/blob/master/themes/blackbird-midnight-color-theme.json#L175
	red := "#ff1131" // added saturation
	redItalic := "italic " + red
	white := "#fdf7cd"
	yellow := "#e1db3f"
	blue := "#268ef8"  // added saturation
	green := "#22e327" // added saturation
	gray := "#5a637e"
	teal := "#00ecd8"
	tealItalic := "italic " + teal

	chromastyles.Register(chroma.MustNewStyle("blackbird", chroma.StyleEntries{chroma.Text: white, chroma.Error: red, chroma.Comment: gray, chroma.Keyword: redItalic, chroma.KeywordNamespace: redItalic, chroma.KeywordType: tealItalic, chroma.Operator: blue, chroma.Punctuation: white, chroma.Name: white, chroma.NameAttribute: white, chroma.NameClass: green, chroma.NameConstant: tealItalic, chroma.NameDecorator: green, chroma.NameException: red, chroma.NameFunction: green, chroma.NameOther: white, chroma.NameTag: yellow, chroma.LiteralNumber: blue, chroma.Literal: yellow, chroma.LiteralDate: yellow, chroma.LiteralString: yellow, chroma.LiteralStringEscape: teal, chroma.GenericDeleted: red, chroma.GenericEmph: "italic", chroma.GenericInserted: green, chroma.GenericStrong: "bold", chroma.GenericSubheading: yellow, chroma.Background: "bg:#000000"}))
}

func themeCMD(line string, u *User) {
	// TODO: make this work with glamour
	u.room.broadcast(NewDevbotMessage("Themes do not currently work because Devzat is switching to using glamour for rendering."))
	if line == "list" {
		u.room.broadcast(NewDevbotMessage("Available themes: " + strings.Join(chromastyles.Names(), ", ")))
		return
	}
	for _, name := range chromastyles.Names() {
		if name == line {
			//markdown.CurrentTheme = chromastyles.Get(name)
			u.room.broadcast(NewDevbotMessage("Theme set to " + name))
			return
		}
	}
	u.room.broadcast(NewDevbotMessage("What theme is that? Use theme list to see what's available."))
}

func asciiArtCMD(_ string, u *User) {
	u.room.broadcast(NewDevbotMessage(Art))
}

func pwdCMD(_ string, u *User) {
	if u.messaging != nil {
		u.writeln(NewNoSenderMessage(u.messaging.Name))
	} else {
		u.room.broadcast(NewDevbotMessage(u.room.name))
	}
}

func shrugCMD(line string, u *User) {
	u.room.broadcast(NewMessage(u, line+` ¯\\_(ツ)_/¯`))
}

func pronounsCMD(line string, u *User) {
	args := strings.Fields(line)

	if line == "" {
		u.room.broadcast(NewDevbotMessage("Set pronouns by providing em or query a user's pronouns!"))
		return
	}

	if len(args) == 1 && strings.HasPrefix(args[0], "@") {
		victim, ok := findUserByName(u.room, args[0][1:])
		if !ok {
			u.room.broadcast(NewDevbotMessage("Who's that?"))
			return
		}
		u.room.broadcast(NewDevbotMessage(victim.Name + "'s pronouns are " + victim.displayPronouns()))
		return
	}

	u.Pronouns = strings.Fields(strings.ReplaceAll(strings.ToLower(line), "\n", ""))
	//u.changeColor(u.Color) // refresh pronouns
	u.room.broadcast(NewDevbotMessage(u.Name + " now goes by " + u.displayPronouns()))
}

func emojisCMD(_ string, u *User) {
	u.room.broadcast(NewDevbotMessage(`See the complete list at https://github.com/ikatyang/emoji-cheat-sheet/  
Here are a few examples (type :emoji_text: to use):  
:doughnut: doughnut  
:yum: yum  
:joy: joy  
:thinking: thinking  
:smile: smile  
:zipper_mouth_face: zipper_mouth_face  
:kangaroo: kangaroo  
:sleepy: sleepy  
:hot_pepper:  hot_pepper  
:face_with_thermometer: face_with_thermometer  
:dumpling: dumpling  
:sunglasses: sunglasses  
:skull: skull`))
}

func commandsRestCMD(_ string, u *User) {
	u.room.broadcast(NewDevbotMessage("The rest  \n" + autogenCommands(RestCMDs)))
}

func manCMD(rest string, u *User) {
	if rest == "" {
		u.room.broadcast(NewDevbotMessage("What command do you want help with?"))
		return
	}

	if rest == "prompt" {
		u.room.broadcast(NewDevbotMessage(`prompt <prompt> sets your prompt

You can use some bash PS1 tags in it.  
The supported tags are:  
* \u: your user name
* \h, \H: devzat colored like your username
* \t, \T: the time in your preferred formatting
* \w: the current room
* \W: the current room with #main aliased to ~
* \S: a space character
* \$: $ for normal users, # for admins

The default prompt is "\u:\S".`))
		return
	}

	if cmd, ok := getCMD(rest); ok {
		u.room.broadcast(NewDevbotMessage("Usage: " + cmd.name + " " + cmd.argsInfo + "  \n" + cmd.info))
		return
	}
	// Plugin commands
	if c, ok := PluginCMDs[rest]; ok {
		u.room.broadcast(NewDevbotMessage("Usage: " + rest + " " + c.argsInfo + "  \n" + c.info))
		return
	}

	u.room.broadcast(NewDevbotMessage("This system has been minimized by removing packages and content that are not required on a system that users do not log into.\n\nTo restore this content, including manpages, you can run the 'unminimize' command. You will still need to ensure the 'man-db' package is installed."))
}

func lsCMD(rest string, u *User) {
	if len(rest) > 0 && rest[0] == '#' {
		if r, ok := Rooms[rest]; ok {
			usersList := ""
			for _, us := range r.users {
				usersList += us.Name + Blue.Paint("/ ")
			}
			u.room.broadcast(NewDevbotMessage(usersList))
			return
		}
	}
	if rest == "-i" { // show ids
		s := ""
		for _, us := range u.room.users {
			s += us.id + " " + us.Name + "  \n"
		}
		u.room.broadcast(NewDevbotMessage(s))
		return
	}
	if rest != "" {
		u.room.broadcast(NewDevbotMessage("ls: " + rest + " Permission denied"))
		return
	}
	roomList := ""
	for _, r := range Rooms {
		roomList += Blue.Paint(r.name + "/ ")
	}
	usersList := ""
	for _, us := range u.room.users {
		usersList += us.Name + Blue.Paint("/ ")
	}
	usersList += Devbot + Blue.Paint("/ ")
	u.room.broadcast(NewDevbotMessage("README.md " + usersList + roomList))
}

func commandsCMD(_ string, u *User) {
	u.room.broadcast(NewDevbotMessage("Commands  \n" + autogenCommands(MainCMDs)))
}

func unameCMD(rest string, u *User) {
	if unameCommit == "" || unameTime == "" {
		u.room.broadcast(NewDevbotMessage("No uname output available. Build Devzat with `" + color.HiYellowString(`go build -ldflags "-X 'main.unameCommit=$(git rev-parse HEAD)' -X 'main.unameTime=$(date)'"`) + "` to enable."))
		return
	}
	u.room.broadcast(NewDevbotMessage("Devzat (" + unameCommit + ") " + unameTime))
}

func uptimeCMD(rest string, u *User) {
	uptime := time.Since(StartupTime)
	u.room.broadcast(NewDevbotMessage(fmt.Sprintf("up %v days, %02d:%02d:%02d", int(uptime.Hours()/24), int(math.Mod(uptime.Hours(), 24)), int(math.Mod(uptime.Minutes(), 60)), int(math.Mod(uptime.Seconds(), 60)))))
}

func neofetchCMD(_ string, u *User) {
	content, err := os.ReadFile(Config.DataDir + "/neofetch.txt")
	if err != nil {
		u.room.broadcast(NewDevbotMessage("Error reading " + Config.DataDir + "/neofetch.txt: " + err.Error()))
		return
	}
	contentSplit := strings.Split(string(content), "\n")
	uptime := time.Since(StartupTime)
	uptimeStr := fmt.Sprintf("%v days, %v hours, %v minutes", int(uptime.Hours()/24), int(math.Mod(uptime.Hours(), 24)), int(math.Mod(uptime.Minutes(), 60)))
	memstats := runtime.MemStats{}
	runtime.ReadMemStats(&memstats)
	yellow := gchalk.RGB(255, 255, 0)
	userHost := yellow(os.Getenv("USER")) + "@" + yellow(os.Getenv("HOSTNAME"))
	colorSwatch1 := "\u001B[30m\u001B[40m   \u001B[31m\u001B[41m   \u001B[32m\u001B[42m   \u001B[33m\u001B[43m   \u001B[34m\u001B[44m   \u001B[35m\u001B[45m   \u001B[36m\u001B[46m   \u001B[37m\u001B[47m   \u001B[m"
	colorSwatch2 := "\u001B[38;5;8m\u001B[48;5;8m   \u001B[38;5;9m\u001B[48;5;9m   \u001B[38;5;10m\u001B[48;5;10m   \u001B[38;5;11m\u001B[48;5;11m   \u001B[38;5;12m\u001B[48;5;12m   \u001B[38;5;13m\u001B[48;5;13m   \u001B[38;5;14m\u001B[48;5;14m   \u001B[38;5;15m\u001B[48;5;15m   \u001B[m"
	properties := []struct {
		Key   string
		Value string
	}{
		{"", userHost},
		{"", strings.Repeat("-", len(userHost))},
		{"OS", "Devzat"},
		{"Uptime", uptimeStr},
		{"Packages", fmt.Sprint(len(PluginCMDs)+len(MainCMDs)+len(RestCMDs)) + " commands"},
		{"Shell", "devzat"},
		{"Memory", fmt.Sprintf("%v MiB alloc / %v MiB sys, %v GC cycles", memstats.Alloc/1024/1024, memstats.Sys/1024/1024, memstats.NumGC)},
		{"", ""},
		{"", colorSwatch1},
		{"", colorSwatch2},
	}
	result := ""
	for i, l := range contentSplit {
		result += l
		if i < len(properties) {
			p := properties[i]
			if p.Key != "" && p.Value != "" {
				result += "   " + yellow(p.Key) + ": " + p.Value
			} else if p.Value != "" {
				result += "   " + p.Value
			}
		}
		result += "  \n"
	}
	u.room.broadcast(NewDevbotMessage(result))
}

func eightBallCMD(_ string, u *User) {
	responses := []string{
		"It is certain, ", "It is decidedly so, ", "Without a doubt, ", "Yes, definitely, ",
		"You may rely on it, ", "As I see it, yes, ", "Most likely, ", "Outlook good, ",
		"Yes, ", "Signs point to yes, ", "Reply hazy, try again, ", "Ask again later, ",
		"Better not tell you now, ", "Cannot predict now, ", "Concentrate and ask again, ",
		"Don't count on it, ", "My reply is no, ", "My sources say no, ", "Outlook not so good, ",
		"Very doubtful, ",
	}
	go func() {
		time.Sleep(time.Second * time.Duration(rand.Intn(10)))
		u.room.broadcast(NewFakeUserMessage("8ball", responses[rand.Intn(len(responses))]+u.Name, u.room))
	}()
}

func rmdirCMD(rest string, u *User) {
	if rest == "#main" {
		u.room.broadcast(NewDevbotMessage("rmdir: failed to remove '" + rest + "': Operation not permitted"))
	} else if room, ok := Rooms[rest]; ok {
		if len(room.users) == 0 {
			delete(Rooms, rest)
			u.room.broadcast(NewDevbotMessage("rmdir: removing directory, '" + rest + "'"))
		} else {
			u.room.broadcast(NewDevbotMessage("rmdir: failed to remove '" + rest + "': Room not empty"))
		}
	} else {
		u.room.broadcast(NewDevbotMessage("rmdir: failed to remove '" + rest + "': No such room"))
	}
}

func logsCMD(rest string, u *User) {
	var lineCount int

	if rest == "" {
		lineCount = 0
	} else {
		var err error
		lineCount, err = strconv.Atoi(rest)
		if err != nil {
			return
		}
	}

	if !auth(u) {
		u.room.broadcast(NewDevbotMessage("Not authorized"))
		return
	}

	for _, line := range GetAdminLog(lineCount) {
		u.writeln(NewDevbotMessage(line))
	}

}

func addUserCMD(line string, u *User) {
	if !auth(u) {
		u.room.broadcast(NewDevbotMessage("Not authorized"))
		return
	}
	parts := strings.SplitN(strings.TrimSpace(line), " ", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		u.room.broadcast(NewDevbotMessage("Usage: adduser `username` `password`"))
		return
	}
	username, password := parts[0], parts[1]
	if err := registerUser(username, password); err != nil {
		u.room.broadcast(NewDevbotMessage("Failed to register user: " + err.Error()))
		return
	}
	u.room.broadcast(NewDevbotMessage("Registered user **" + cleanName(username) + "**"))
}

func removeUserCMD(line string, u *User) {
	if !auth(u) {
		u.room.broadcast(NewDevbotMessage("Not authorized"))
		return
	}
	username := strings.TrimSpace(line)
	if username == "" {
		u.room.broadcast(NewDevbotMessage("Usage: removeuser `username`"))
		return
	}
	if removeRegisteredUser(username) {
		u.room.broadcast(NewDevbotMessage("Removed user **" + cleanName(username) + "**"))
	} else {
		u.room.broadcast(NewDevbotMessage("User **" + cleanName(username) + "** not found"))
	}
}

func listUsersCMD(_ string, u *User) {
	if !auth(u) {
		u.room.broadcast(NewDevbotMessage("Not authorized"))
		return
	}
	userAuthMu.RLock()
	names := make([]string, 0, len(UserAuthStore))
	for name := range UserAuthStore {
		names = append(names, name)
	}
	userAuthMu.RUnlock()
	if len(names) == 0 {
		u.room.broadcast(NewDevbotMessage("No registered users"))
		return
	}
	sort.Strings(names)
	msg := "Registered users:  \n"
	for i, name := range names {
		msg += Cyan.Cyan(strconv.Itoa(i+1)) + ". " + name + "  \n"
	}
	u.room.broadcast(NewDevbotMessage(msg))
}

func passwdCMD(_ string, u *User) {
	if u.authName == "" {
		u.room.broadcast(NewDevbotMessage("You are not logged in with a registered username"))
		return
	}
	u.writeln(NewNoSenderMessage("Changing password for **" + u.authName + "**"))
	oldPass, err := u.term.ReadPassword("Current password: ")
	if err != nil {
		return
	}
	if !verifyPassword(u.authName, oldPass) {
		u.room.broadcast(NewDevbotMessage("Incorrect current password"))
		return
	}
	newPass, err := u.term.ReadPassword("New password: ")
	if err != nil {
		return
	}
	if newPass == "" {
		u.room.broadcast(NewDevbotMessage("Password cannot be empty"))
		return
	}
	confirm, err := u.term.ReadPassword("Confirm new password: ")
	if err != nil {
		return
	}
	if newPass != confirm {
		u.room.broadcast(NewDevbotMessage("Passwords do not match"))
		return
	}
	if err = registerUser(u.authName, newPass); err != nil {
		u.room.broadcast(NewDevbotMessage("Failed to change password: " + err.Error()))
		return
	}
	u.room.broadcast(NewDevbotMessage("Password changed successfully"))
}
