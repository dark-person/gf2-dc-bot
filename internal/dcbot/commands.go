package dcbot

import (
	"github.com/bwmarrin/discordgo"
	"github.com/rs/zerolog/log"
)

// slashCommands defines all slash commands to be registered on Discord.
var slashCommands = []*discordgo.ApplicationCommand{
	{Name: "gf2-help", Description: "幫助訊息"},
	{Name: "gf2-remind", Description: "提醒今天有什麼要做"},
}

// registerCommands registers all defined slash commands to Discord globally.
func (bm *BotManager) registerCommands() error {
	// Overwrite global application commands with current command list
	_, err := bm.session.ApplicationCommandBulkOverwrite(bm.session.State.User.ID, "", slashCommands)
	return err
}

// interactionCreate will be called (due to AddHandler)
// every time a new interaction is triggered by a user on Discord.
func (bm *BotManager) interactionCreate(s *discordgo.Session, i *discordgo.InteractionCreate) {
	// Ignore interactions that are not application (slash) commands
	if i.Type != discordgo.InteractionApplicationCommand {
		return
	}

	cmdName := i.ApplicationCommandData().Name

	log.Trace().
		Timestamp().
		Str("Channel", i.ChannelID).
		Str("Command", cmdName).
		Msg("Slash Command interaction detected")

	// Prepare response content based on slash command name
	var content string
	switch cmdName {
	case "gf2-help":
		// Help command
		content = bm.persona.Help()
	case "gf2-remind":
		// Daily reminder command
		content = bm.getDailyReminderMsg()
	default:
		log.Warn().Str("command", cmdName).Msg("Unsupported command detected")
		return
	}

	// Send interaction response back to Discord channel
	err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Content: content,
		},
	})

	if err != nil {
		log.Error().Err(err).Send()
	}
}
