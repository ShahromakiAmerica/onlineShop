package main

import (
	"database/sql"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	_ "github.com/lib/pq"
)

const adminChatID int64 = 5904038090

var userCarts = make(map[int64]map[int]int)

type AddProductState struct {
	Step    int
	Title   string
	Price   float64
	Stock   int
	PhotoID string
}

var adminState = make(map[int64]*AddProductState)

func initDB(db *sql.DB) {
	queries := []string{
		`CREATE TABLE IF NOT EXISTS Products (
			ID SERIAL PRIMARY KEY,
			Title TEXT NOT NULL,
			Price NUMERIC(10, 2) NOT NULL,
			Stock INT NOT NULL,
			PhotoID TEXT
		);`,
		`CREATE TABLE IF NOT EXISTS Orders (
			ID SERIAL PRIMARY KEY,
			UserID BIGINT NOT NULL,
			CustomerName TEXT,
			Username TEXT,
			TotalPrice NUMERIC(10, 2) NOT NULL,
			Status TEXT DEFAULT 'Дар баррасӣ'
		);`,
	}

	for _, q := range queries {
		_, err := db.Exec(q)
		if err != nil {
			log.Fatalf("❌ Хатогии эҷоди ҷадвалҳо: %v", err)
		}
	}
}

func main() {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		log.Fatal("DATABASE_URL пайдо нашуд")
	}

	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		log.Fatal("Хатогии пайвастшавӣ ба база:", err)
	}
	defer db.Close()

	initDB(db)

	botToken := os.Getenv("BOT_TOKEN")
	if botToken == "" {
		botToken = "8785150413:AAFG2IR_pZ1k6wu2jKkZ72JZqWr0o85SKh4"
	}

	bot, err := tgbotapi.NewBotAPI(botToken)
	if err != nil {
		log.Printf("Хатогӣ дар токен: %v", err)
		return
	}

	bot.Debug = true
	log.Printf("Бот муваффақона фаъол шуд: %s", bot.Self.UserName)

	u := tgbotapi.NewUpdate(0)
	u.Timeout = 60

	updates := bot.GetUpdatesChan(u)

	for update := range updates {
		if update.CallbackQuery != nil {
			handleCallback(bot, update.CallbackQuery, db)
			continue
		}

		if update.Message == nil {
			continue
		}

		chatID := update.Message.Chat.ID
		text := update.Message.Text

		if state, exists := adminState[chatID]; exists {
			handleAdminInput(bot, update.Message, state, db)
			continue
		}

		if text == "/start" {
			sendMainMenu(bot, chatID)
		} else if text == "/addproduct" && chatID == adminChatID {
			adminState[chatID] = &AddProductState{Step: 1}
			msg := tgbotapi.NewMessage(chatID, "📝 **Номи маҳсулоти навро ворид кунед:**")
			msg.ParseMode = "Markdown"
			bot.Send(msg)
		} else if text == "/stats" && chatID == adminChatID {
			showStats(bot, chatID, db)
		} else if text == "🛍 Каталог" {
			sendCatalogFromDB(bot, chatID, db)
		} else if text == "🛒 Сабад" {
			showCart(bot, chatID, db)
		} else if text == "📞 Алоқа" {
			msg := tgbotapi.NewMessage(chatID, "📞 Барои алоқа ва саволҳо: +992900000000\n📍 Суроға: ш. Душанбе")
			bot.Send(msg)
		}
	}
}

func handleAdminInput(bot *tgbotapi.BotAPI, msg *tgbotapi.Message, state *AddProductState, db *sql.DB) {
	chatID := msg.Chat.ID

	switch state.Step {
	case 1:
		state.Title = msg.Text
		state.Step = 2
		reply := tgbotapi.NewMessage(chatID, fmt.Sprintf("💰 Номи маҳсулот: **%s**\n\nАкнун **нархро** ворид кунед (масалан: 150):", state.Title))
		reply.ParseMode = "Markdown"
		bot.Send(reply)

	case 2:
		price, err := strconv.ParseFloat(msg.Text, 64)
		if err != nil {
			reply := tgbotapi.NewMessage(chatID, "❌ Лутфан нархро бо рақам ворид кунед:")
			bot.Send(reply)
			return
		}
		state.Price = price
		state.Step = 3
		reply := tgbotapi.NewMessage(chatID, "📊 Акнун **миқдор дар склад (Stock)**-ро ворид кунед:")
		reply.ParseMode = "Markdown"
		bot.Send(reply)

	case 3:
		stock, err := strconv.Atoi(msg.Text)
		if err != nil {
			reply := tgbotapi.NewMessage(chatID, "❌ Лутфан миқдорро бо рақами бутун ворид кунед:")
			bot.Send(reply)
			return
		}
		state.Stock = stock
		state.Step = 4
		reply := tgbotapi.NewMessage(chatID, "🖼 **Акси маҳсулотро фиристед** (ё калимаи /skip -ро нависед):")
		reply.ParseMode = "Markdown"
		bot.Send(reply)

	case 4:
		photoID := ""
		if len(msg.Photo) > 0 {
			photoID = msg.Photo[len(msg.Photo)-1].FileID
		}

		_, err := db.Exec("INSERT INTO Products (Title, Price, Stock, PhotoID) VALUES ($1, $2, $3, $4)",
			state.Title, state.Price, state.Stock, photoID)
		if err != nil {
			log.Printf("❌ Хатогии SQL: %v", err)
			reply := tgbotapi.NewMessage(chatID, "❌ Хатогӣ ҳангоми сабти маҳсулот.")
			bot.Send(reply)
		} else {
			reply := tgbotapi.NewMessage(chatID, fmt.Sprintf("🎉 **Маҳсулот бо муваффақият илова шуд!**\n\n📦 Ном: %s\n💰 Нарх: %.2f сомонӣ\n📊 Склад: %d шт.", state.Title, state.Price, state.Stock))
			reply.ParseMode = "Markdown"
			bot.Send(reply)
		}

		delete(adminState, chatID)
	}
}

func sendMainMenu(bot *tgbotapi.BotAPI, chatID int64) {
	msg := tgbotapi.NewMessage(chatID, "Хуш омадед ба мағозаи мо! Интихоб кунед:")
	btnCatalog := tgbotapi.NewKeyboardButton("🛍 Каталог")
	btnCart := tgbotapi.NewKeyboardButton("🛒 Сабад")
	btnContact := tgbotapi.NewKeyboardButton("📞 Алоқа")

	keyboard := tgbotapi.NewReplyKeyboard(
		tgbotapi.NewKeyboardButtonRow(btnCatalog, btnCart),
		tgbotapi.NewKeyboardButtonRow(btnContact),
	)
	msg.ReplyMarkup = keyboard
	bot.Send(msg)
}

func sendCatalogFromDB(bot *tgbotapi.BotAPI, chatID int64, db *sql.DB) {
	rows, err := db.Query("SELECT ID, Title, Price, Stock, COALESCE(PhotoID, '') FROM Products WHERE Stock > 0")
	if err != nil {
		log.Printf("❌ ХАТОГИИ SQL: %v\n", err)
		msg := tgbotapi.NewMessage(chatID, "Хатогӣ ҳангоми боргирии каталог.")
		bot.Send(msg)
		return
	}
	defer rows.Close()

	hasProducts := false
	for rows.Next() {
		hasProducts = true
		var id, stock int
		var title, photoID string
		var price float64
		rows.Scan(&id, &title, &price, &stock, &photoID)

		caption := fmt.Sprintf("📦 **%s**\n💰 Нарх: %.2f сомонӣ\n📊 Дона дар склад: %d шт.", title, price, stock)
		inlineBtn := tgbotapi.NewInlineKeyboardButtonData("🛒 Илова ба сабад", fmt.Sprintf("add_%d", id))

		if chatID == adminChatID {
			btnDelete := tgbotapi.NewInlineKeyboardButtonData("🗑 Нест кардан", fmt.Sprintf("del_%d", id))
			if photoID != "" {
				photoMsg := tgbotapi.NewPhoto(chatID, tgbotapi.FileID(photoID))
				photoMsg.Caption = caption
				photoMsg.ParseMode = "Markdown"
				photoMsg.ReplyMarkup = tgbotapi.NewInlineKeyboardMarkup(
					tgbotapi.NewInlineKeyboardRow(inlineBtn, btnDelete),
				)
				bot.Send(photoMsg)
			} else {
				msg := tgbotapi.NewMessage(chatID, caption)
				msg.ParseMode = "Markdown"
				msg.ReplyMarkup = tgbotapi.NewInlineKeyboardMarkup(
					tgbotapi.NewInlineKeyboardRow(inlineBtn, btnDelete),
				)
				bot.Send(msg)
			}
		} else {
			if photoID != "" {
				photoMsg := tgbotapi.NewPhoto(chatID, tgbotapi.FileID(photoID))
				photoMsg.Caption = caption
				photoMsg.ParseMode = "Markdown"
				photoMsg.ReplyMarkup = tgbotapi.NewInlineKeyboardMarkup(
					tgbotapi.NewInlineKeyboardRow(inlineBtn),
				)
				bot.Send(photoMsg)
			} else {
				msg := tgbotapi.NewMessage(chatID, caption)
				msg.ParseMode = "Markdown"
				msg.ReplyMarkup = tgbotapi.NewInlineKeyboardMarkup(
					tgbotapi.NewInlineKeyboardRow(inlineBtn),
				)
				bot.Send(msg)
			}
		}
	}

	if !hasProducts {
		msg := tgbotapi.NewMessage(chatID, "Дар ҳоли ҳозир маҳсулот дар мағоза нест.")
		bot.Send(msg)
	}
}

func addToCart(chatID int64, productID int) {
	if _, exists := userCarts[chatID]; !exists {
		userCarts[chatID] = make(map[int]int)
	}
	userCarts[chatID][productID]++
}

func handleCallback(bot *tgbotapi.BotAPI, callback *tgbotapi.CallbackQuery, db *sql.DB) {
	chatID := callback.Message.Chat.ID
	data := callback.Data

	if strings.HasPrefix(data, "add_") {
		prodIDStr := strings.TrimPrefix(data, "add_")
		prodID, _ := strconv.Atoi(prodIDStr)

		var stock int
		err := db.QueryRow("SELECT Stock FROM Products WHERE ID = $1", prodID).Scan(&stock)
		if err == nil && userCarts[chatID][prodID] >= stock {
			callbackConfig := tgbotapi.NewCallback(callback.ID, "❌ Дигар дар склад нест!")
			bot.Request(callbackConfig)
			return
		}

		addToCart(chatID, prodID)

		callbackConfig := tgbotapi.NewCallback(callback.ID, "✅ Маҳсулот ба сабад илова шуд!")
		bot.Request(callbackConfig)

	} else if strings.HasPrefix(data, "del_") && chatID == adminChatID {
		prodIDStr := strings.TrimPrefix(data, "del_")
		prodID, _ := strconv.Atoi(prodIDStr)

		_, _ = db.Exec("DELETE FROM Products WHERE ID = $1", prodID)

		callbackConfig := tgbotapi.NewCallback(callback.ID, "🗑 Маҳсулот нест карда шуд!")
		bot.Request(callbackConfig)

		msg := tgbotapi.NewMessage(chatID, "🗑 Маҳсулот бо муваффақият аз база нест карда шуд.")
		bot.Send(msg)

	} else if data == "clear_cart" {
		delete(userCarts, chatID)
		callbackConfig := tgbotapi.NewCallback(callback.ID, "🗑 Сабад тоза карда шуд.")
		bot.Request(callbackConfig)

	} else if data == "checkout" {
		cart, exists := userCarts[chatID]
		if !exists || len(cart) == 0 {
			callbackConfig := tgbotapi.NewCallback(callback.ID, "❌ Сабади шумо холӣ аст!")
			bot.Request(callbackConfig)
			return
		}

		username := callback.From.UserName
		firstName := callback.From.FirstName
		orderItemsText := ""
		total := 0.0

		for prodID, count := range cart {
			var title string
			var price float64
			var stock int
			err := db.QueryRow("SELECT Title, Price, Stock FROM Products WHERE ID = $1", prodID).Scan(&title, &price, &stock)
			if err != nil {
				continue
			}

			if stock < count {
				msg := tgbotapi.NewMessage(chatID, fmt.Sprintf("❌ Мутаассифона, %s ба миқдори кофӣ дар склад нест.", title))
				bot.Send(msg)
				return
			}

			itemTotal := price * float64(count)
			total += itemTotal
			orderItemsText += fmt.Sprintf("• %s x%d = %.2f сомонӣ\n", title, count, itemTotal)

			_, _ = db.Exec("UPDATE Products SET Stock = Stock - $1 WHERE ID = $2", count, prodID)
		}

		var orderID int
		err := db.QueryRow("INSERT INTO Orders (UserID, CustomerName, Username, TotalPrice) VALUES ($1, $2, $3, $4) RETURNING ID",
			chatID, firstName, username, total).Scan(&orderID)
		if err != nil {
			log.Printf("❌ Хатогии сабти Orders: %v", err)
		}

		orderText := fmt.Sprintf("🚨 **ФАРМОИШИ НАВ #%d**\n\n👤 **Харидор:** %s (@%s)\n🆔 **ID:** %d\n\n📦 **Маҳсулотҳо:**\n%s\n💵 **Ҳамагӣ:** %.2f сомонӣ",
			orderID, firstName, username, chatID, orderItemsText, total)

		if adminChatID != 0 {
			adminMsg := tgbotapi.NewMessage(adminChatID, orderText)
			adminMsg.ParseMode = "Markdown"

			btnAccept := tgbotapi.NewInlineKeyboardButtonData("✅ Қабул кардан", fmt.Sprintf("accept_%d_%d", orderID, chatID))
			btnReject := tgbotapi.NewInlineKeyboardButtonData("❌ Рад кардан", fmt.Sprintf("reject_%d_%d", orderID, chatID))

			adminMsg.ReplyMarkup = tgbotapi.NewInlineKeyboardMarkup(
				tgbotapi.NewInlineKeyboardRow(btnAccept, btnReject),
			)
			bot.Send(adminMsg)
		}

		callbackConfig := tgbotapi.NewCallback(callback.ID, "✅ Заказ қабул шуд!")
		bot.Request(callbackConfig)

		msg := tgbotapi.NewMessage(chatID, fmt.Sprintf("🎉 Фармоиши #%d муваффақона қабул шуд ва дар баррасӣ аст!", orderID))
		bot.Send(msg)

		delete(userCarts, chatID)

	} else if strings.HasPrefix(data, "accept_") {
		parts := strings.Split(data, "_")
		orderID := parts[1]
		clientChatID, _ := strconv.ParseInt(parts[2], 10, 64)

		_, _ = db.Exec("UPDATE Orders SET Status = 'Қабул шуд' WHERE ID = $1", orderID)

		callbackConfig := tgbotapi.NewCallback(callback.ID, "✅ Фармоиш қабул шуд!")
		bot.Request(callbackConfig)

		clientMsg := tgbotapi.NewMessage(clientChatID, fmt.Sprintf("✅ Фармоиши шумо **#%s** аз тарафи админ қабул шуд ва ба зудӣ фиристода мешавад!", orderID))
		clientMsg.ParseMode = "Markdown"
		bot.Send(clientMsg)

	} else if strings.HasPrefix(data, "reject_") {
		parts := strings.Split(data, "_")
		orderID := parts[1]
		clientChatID, _ := strconv.ParseInt(parts[2], 10, 64)

		_, _ = db.Exec("UPDATE Orders SET Status = 'Рад шуд' WHERE ID = $1", orderID)

		callbackConfig := tgbotapi.NewCallback(callback.ID, "❌ Фармоиш рад шуд!")
		bot.Request(callbackConfig)

		clientMsg := tgbotapi.NewMessage(clientChatID, fmt.Sprintf("❌ Мутаассифона, фармоиши шумо **#%s** рад карда шуд.", orderID))
		clientMsg.ParseMode = "Markdown"
		bot.Send(clientMsg)
	}
}

func showStats(bot *tgbotapi.BotAPI, chatID int64, db *sql.DB) {
	var totalOrders int
	var totalSum float64

	_ = db.QueryRow("SELECT COUNT(*), COALESCE(SUM(TotalPrice), 0) FROM Orders WHERE Status = 'Қабул шуд'").Scan(&totalOrders, &totalSum)

	msgText := fmt.Sprintf("📊 **СТАТИСТИКАИ ФУРӮШ:**\n\n✅ Фармоишҳои қабулшуда: %d шт.\n💰 Суммаи умумӣ: %.2f сомонӣ", totalOrders, totalSum)
	msg := tgbotapi.NewMessage(chatID, msgText)
	msg.ParseMode = "Markdown"
	bot.Send(msg)
}

func showCart(bot *tgbotapi.BotAPI, chatID int64, db *sql.DB) {
	cart, exists := userCarts[chatID]
	if !exists || len(cart) == 0 {
		msg := tgbotapi.NewMessage(chatID, "🛒 Сабади шумо ҳоло холӣ аст.")
		bot.Send(msg)
		return
	}

	total := 0.0
	responseText := "🛒 **Сабади шумо:**\n\n"

	for prodID, count := range cart {
		var title string
		var price float64
		err := db.QueryRow("SELECT Title, Price FROM Products WHERE ID = $1", prodID).Scan(&title, &price)
		if err != nil {
			continue
		}
		itemTotal := price * float64(count)
		total += itemTotal
		responseText += fmt.Sprintf("🔹 %s x%d = %.2f сомонӣ\n", title, count, itemTotal)
	}

	responseText += fmt.Sprintf("\n💵 **Ҳамагӣ:** %.2f сомонӣ", total)

	msg := tgbotapi.NewMessage(chatID, responseText)
	msg.ParseMode = "Markdown"

	btnCheckout := tgbotapi.NewInlineKeyboardButtonData("✅ Оформление заказа", "checkout")
	btnClear := tgbotapi.NewInlineKeyboardButtonData("🗑 Тоза кардани сабад", "clear_cart")

	msg.ReplyMarkup = tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(btnCheckout),
		tgbotapi.NewInlineKeyboardRow(btnClear),
	)

	bot.Send(msg)
}
