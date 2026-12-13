package dcbot

import (
	"fmt"
	"slices"
	"strings"

	"github.com/bwmarrin/discordgo"
	"github.com/dark-person/gf2-dc-bot/internal/calendar"
	"github.com/rs/zerolog/log"
)

const (
	cmdAddEvent            = "gf2-add-event"
	customIDAddEventSelect = "gf2_add_event_select"
	customIDAddEventCancel = "gf2_add_event_cancel"
	customIDAddEventModal  = "gf2_add_event_modal:"
	customIDInputStartDate = "gf2_input_start_date"
	customIDInputEndDate   = "gf2_input_end_date"
)

// adminSlashCommands defines guild-scoped slash commands for admin operations.
var adminSlashCommands = []*discordgo.ApplicationCommand{
	{
		Name:        cmdAddEvent,
		Description: "新增活動日程 (管理員專用)",
	},
}

// registerAdminCommands registers admin-only slash commands on the guild of AdminChannel.
func (bm *BotManager) registerAdminCommands() error {
	// Skip registration if AdminChannel is not set
	if bm.cfg.AdminChannel == "" {
		log.Warn().Msg("Admin channel ID not set; skipping admin slash command registration.")
		return nil
	}

	// Query channel details to resolve target guild ID
	ch, err := bm.session.Channel(bm.cfg.AdminChannel)
	if err != nil {
		return fmt.Errorf("failed to get admin channel %s: %v", bm.cfg.AdminChannel, err)
	}

	if ch.GuildID == "" {
		return fmt.Errorf("admin channel %s does not belong to a guild", bm.cfg.AdminChannel)
	}

	// Register admin commands only on the resolved guild
	_, err = bm.session.ApplicationCommandBulkOverwrite(bm.session.State.User.ID, ch.GuildID, adminSlashCommands)
	if err != nil {
		return err
	}

	log.Debug().
		Str("GuildID", ch.GuildID).
		Str("AdminChannel", bm.cfg.AdminChannel).
		Msg("Admin slash commands registered.")
	return nil
}

// getInteractionUserID returns the Discord user ID of the caller for guild or DM interactions.
func getInteractionUserID(i *discordgo.InteractionCreate) string {
	if i.Member != nil && i.Member.User != nil {
		return i.Member.User.ID
	}
	if i.User != nil {
		return i.User.ID
	}
	return ""
}

// validateAdminInteraction checks that the interaction occurs in AdminChannel
// and is triggered by an allowed admin user (from config admin.user or Discord Administrator role).
func (bm *BotManager) validateAdminInteraction(s *discordgo.Session, i *discordgo.InteractionCreate) bool {
	// Validate channel is allowed to edit events
	if bm.cfg.AdminChannel == "" || i.ChannelID != bm.cfg.AdminChannel {
		respondEphemeral(s, i, "此指令僅限於指定的管理員頻道中使用。")
		return false
	}

	// Validate caller is listed in admin.user or holds Discord Administrator permission
	userID := getInteractionUserID(i)
	isConfigAdmin := userID != "" && slices.Contains(bm.cfg.AdminUsers, userID)
	isDiscordAdmin := i.Member != nil && i.Member.Permissions&discordgo.PermissionAdministrator != 0

	if !isConfigAdmin && !isDiscordAdmin {
		respondEphemeral(s, i, "權限不足，此操作僅限管理員執行。")
		return false
	}

	return true
}

// handleAddEventCommand starts the interactive workflow for adding a new row to calendar_ranged.
func (bm *BotManager) handleAddEventCommand(s *discordgo.Session, i *discordgo.InteractionCreate) {
	if !bm.validateAdminInteraction(s, i) {
		return
	}

	// Fetch selectable schedule names from const_schedule_name
	names, err := bm.cal.GetScheduleNames()
	if err != nil {
		log.Error().Err(err).Msg("Failed to query schedule names for add-event command.")
		respondEphemeral(s, i, "讀取活動清單失敗。")
		return
	}

	if len(names) == 0 {
		respondEphemeral(s, i, "目前沒有可新增的活動項目。")
		return
	}

	// Build dropdown menu options (Discord allows at most 25 options per SelectMenu)
	options := make([]discordgo.SelectMenuOption, 0, len(names))
	for index, name := range names {
		if index >= 25 {
			break
		}
		options = append(options, discordgo.SelectMenuOption{
			Label: name,
			Value: name,
		})
	}

	// Respond ephemerally with event dropdown menu and cancel button
	err = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Content: "請選擇要新增的活動項目（或點擊取消結束操作）：",
			Flags:   discordgo.MessageFlagsEphemeral,
			Components: []discordgo.MessageComponent{
				discordgo.ActionsRow{
					Components: []discordgo.MessageComponent{
						discordgo.SelectMenu{
							CustomID:    customIDAddEventSelect,
							Placeholder: "選擇活動名稱",
							Options:     options,
						},
					},
				},
				discordgo.ActionsRow{
					Components: []discordgo.MessageComponent{
						discordgo.Button{
							CustomID: customIDAddEventCancel,
							Label:    "取消",
							Style:    discordgo.DangerButton,
						},
					},
				},
			},
		},
	})

	if err != nil {
		log.Error().Err(err).Send()
	}
}

// handleMessageComponent handles dropdown selection and cancel button clicks for admin workflows.
func (bm *BotManager) handleMessageComponent(s *discordgo.Session, i *discordgo.InteractionCreate) {
	data := i.MessageComponentData()

	switch data.CustomID {
	case customIDAddEventCancel:
		if !bm.validateAdminInteraction(s, i) {
			return
		}

		// Stop entire operation and remove interactive components
		updateInteractionMessage(s, i, "已取消新增活動操作。")

	case customIDAddEventSelect:
		if !bm.validateAdminInteraction(s, i) {
			return
		}

		if len(data.Values) == 0 {
			updateInteractionMessage(s, i, "未選擇任何活動，操作已終止。")
			return
		}

		selectedEvent := data.Values[0]

		// Prompt admin to input start date and end date in yyyyMMdd format via modal
		err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
			Type: discordgo.InteractionResponseModal,
			Data: &discordgo.InteractionResponseData{
				CustomID: customIDAddEventModal + selectedEvent,
				Title:    fmt.Sprintf("新增活動：%s", selectedEvent),
				Components: []discordgo.MessageComponent{
					discordgo.ActionsRow{
						Components: []discordgo.MessageComponent{
							discordgo.TextInput{
								CustomID:    customIDInputStartDate,
								Label:       "開始日期 (格式: yyyyMMdd)",
								Style:       discordgo.TextInputShort,
								Placeholder: "例如: 20261201",
								Required:    true,
								MinLength:   8,
								MaxLength:   8,
							},
						},
					},
					discordgo.ActionsRow{
						Components: []discordgo.MessageComponent{
							discordgo.TextInput{
								CustomID:    customIDInputEndDate,
								Label:       "結束日期 (格式: yyyyMMdd)",
								Style:       discordgo.TextInputShort,
								Placeholder: "例如: 20261215",
								Required:    true,
								MinLength:   8,
								MaxLength:   8,
							},
						},
					},
				},
			},
		})

		if err != nil {
			log.Error().Err(err).Send()
		}

	default:
		log.Warn().Any("type", data.CustomID).Msg("Unknown data")
	}
}

// handleModalSubmit validates the submitted date range and inserts the new row into calendar_ranged.
func (bm *BotManager) handleModalSubmit(s *discordgo.Session, i *discordgo.InteractionCreate) {
	data := i.ModalSubmitData()

	// Ignore unrelated modals
	if !strings.HasPrefix(data.CustomID, customIDAddEventModal) {
		return
	}

	if !bm.validateAdminInteraction(s, i) {
		return
	}

	scheduleName := strings.TrimPrefix(data.CustomID, customIDAddEventModal)
	startStr := getModalInputValue(data, customIDInputStartDate)
	endStr := getModalInputValue(data, customIDInputEndDate)

	// Validate date format (yyyyMMdd) and date range order
	startAt, endAt, err := calendar.ParseDateRange(startStr, endStr)
	if err != nil {
		finishModalInteraction(s, i, fmt.Sprintf("日期驗證失敗 (%v)，操作已終止。", err))
		return
	}

	// Insert validated row into calendar_ranged table
	err = bm.cal.AddRangedActivity(scheduleName, startAt, endAt)
	if err != nil {
		log.Error().
			Err(err).
			Str("Event", scheduleName).
			Int("StartAt", startAt).
			Int("EndAt", endAt).
			Msg("Failed to insert ranged activity.")
		finishModalInteraction(s, i, fmt.Sprintf("新增活動失敗 (%v)，操作已終止。", err))
		return
	}

	log.Info().
		Str("Event", scheduleName).
		Int("StartAt", startAt).
		Int("EndAt", endAt).
		Msg("New ranged activity added by admin.")

	finishModalInteraction(s, i, fmt.Sprintf("已成功新增活動：**%s** (`%d` ~ `%d`)", scheduleName, startAt, endAt))
}

// getModalInputValue extracts the text value for a given TextInput CustomID from modal submission data.
func getModalInputValue(data discordgo.ModalSubmitInteractionData, customID string) string {
	for _, comp := range data.Components {
		row, ok := comp.(*discordgo.ActionsRow)
		if !ok {
			continue
		}
		for _, inner := range row.Components {
			input, ok := inner.(*discordgo.TextInput)
			if ok && input.CustomID == customID {
				return input.Value
			}
		}
	}

	return ""
}

// respondEphemeral sends a private interaction message visible only to the caller.
func respondEphemeral(s *discordgo.Session, i *discordgo.InteractionCreate, content string) {
	err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Content: content,
			Flags:   discordgo.MessageFlagsEphemeral,
		},
	})

	if err != nil {
		log.Error().Err(err).Send()
	}
}

// updateInteractionMessage updates the source component message and clears all interactive components.
func updateInteractionMessage(s *discordgo.Session, i *discordgo.InteractionCreate, content string) {
	err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseUpdateMessage,
		Data: &discordgo.InteractionResponseData{
			Content:    content,
			Components: []discordgo.MessageComponent{},
		},
	})

	if err != nil {
		log.Error().Err(err).Send()
	}
}

// finishModalInteraction updates the original dropdown message to close out the flow,
// falling back to a new ephemeral message if the original message was already dismissed.
func finishModalInteraction(s *discordgo.Session, i *discordgo.InteractionCreate, content string) {
	if i.Message != nil {
		err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
			Type: discordgo.InteractionResponseUpdateMessage,
			Data: &discordgo.InteractionResponseData{
				Content:    content,
				Components: []discordgo.MessageComponent{},
			},
		})
		if err == nil {
			return
		}
	}

	respondEphemeral(s, i, content)
}
