export default {
  menu: {
    serial: {
      port: "Port",
      baudRate: "Prędkość (baud)",
      dataBits: "Bity danych",
      stopBits: "Bity stopu",
      parity: "Parzystość",
      flowControl: "Kontrola przepływu",
      placeholders: {
        port: "Wybierz port",
        baudRate: "Wprowadź prędkość",
        dataBits: "Wybierz bity danych",
        stopBits: "Wybierz bity stopu",
        parity: "Wybierz parzystość",
        flowControl: "Wybierz kontrolę przepływu",
      },
      options: {
        parity: {
          none: "Brak",
          odd: "Nieparzysta",
          even: "Parzysta",
          mark: "Znacznik",
          space: "Spacja",
        }
      }
    },
    theme: {
      font: "Czcionka",
      fontSize: "Rozmiar czcionki",
      placeholders: {
        font: "Wybierz czcionkę",
        fontSize: "Wprowadź rozmiar czcionki",
      },
      buttons: {
        connect: "Połącz",
        disconnect: "Rozłącz",
      }
    },
    transfer: {
      title: "Transfer plików",
      protocol: "Protokół",
      direction: "Kierunek",
      send: "Wyślij do urządzenia",
      receive: "Odbierz z urządzenia",
      files: "Pliki",
      noFiles: "Nie wybrano plików",
      start: "Rozpocznij transfer",
      cancel: "Anuluj",
      clear: "Wyczyść",
      receivedFiles: "Otrzymane pliki",
      hint: "Wysyłanie: przeglądarka → urządzenie; Odbieranie: urządzenie → przeglądarka",
      state: {
        running: "Przesyłanie",
        completed: "Zakończono",
        failed: "Błąd",
        cancelled: "Anulowano",
      },
    }
  },
  message: {
    no_port: "Wybierz port",
    websocket_disconnected: "Połączenie WebSocket zostało przerwane. Sprawdź sieć lub połącz ponownie.",
    websocket_error: "Wystąpił błąd WebSocket. Sprawdź sieć lub połącz ponownie.",
    websocket_params_changed: "Parametry formularza uległy zmianie, połączenie WebSocket zostało przerwane.",
    transfer_no_files: "Wybierz pliki do wysłania",
    transfer_started: "Transfer plików rozpoczęty",
    transfer_completed: "Transfer plików zakończony",
    transfer_failed: "Transfer plików nie powiódł się",
    transfer_cancelled: "Transfer plików anulowany",
    transfer_busy: "Port szeregowy jest zajęty innym transferem",
    transfer_request_failed: "Żądanie transferu nie powiodło się"
  },
  log: {
    api_key_not_available: "Klucz API jest niedostępny. Najpierw wprowadź klucz API.",
    websocket_connected: "WebSocket jest połączony.",
    websocket_disconnected: "WebSocket jest rozłączony.",
    websocket_error: "Wystąpił błąd WebSocket:",
    websocket_manually_disconnect: "WebSocket został ręcznie rozłączony.",
  }
}
