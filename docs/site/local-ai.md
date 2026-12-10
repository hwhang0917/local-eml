# Ask AI with a local model

**Ask** lets you question your archive in plain words, such as "When does my lease end?" or "Summarize my last emails with the bank". A model you run yourself in [Ollama](https://ollama.com), on your own computer, answers by searching and reading your mail. Nothing is sent to a cloud AI service.

## Set it up

1. Install Ollama from [ollama.com](https://ollama.com) and start it.
2. Download a model that can call tools. A model of 7B parameters or more answers far better than a small one:

   ```sh
   ollama pull qwen3:8b
   ```

   Llama 3.1 and Mistral Small work too. The model has to support tool calling.
3. In Local Eml, open **Settings → AI → Ask**, turn on **Ask AI with a model on this computer** and pick the model.
4. **Ask** appears in the top bar.

The server address is `http://127.0.0.1:11434`, where Ollama listens out of the box. If you changed Ollama's port, change the address too.

## Which model to pick

**Settings → AI → Ask** suggests a model for your computer. It reads how much memory a model can use: 90% of the graphics card's own memory (the desktop keeps some) (NVIDIA through `nvidia-smi`, AMD on Linux through the driver), about two thirds of the memory on an Apple Silicon Mac, or 60% of the RAM on a computer without a graphics card. It then picks the largest Qwen 3 model that fits together with its conversation memory (about 2 to 4 GB for Ask's 16K-token context) and Ollama's working space, and gives you the `ollama pull` command. Qwen 3 is on the list because every size can call tools and it reads Korean and Japanese mail well. This check only runs local commands; nothing is looked up online.

Once the model has answered once, the page also shows how much of it sits in graphics memory. If only part of it fits, the rest runs on the processor and answers get much slower; pick a smaller model.

## How it answers

The model gets the same read-only tools as [AI agents](./ai-agents): search, read a message, read a conversation, list and read attachments, and look up contacts. Under the question you see each step it took ("Searched for 'contract renewal'", "Read 'Contract renewal'"). The answer links the messages it used, and **Messages it looked at** lists every message the tools returned. Click one to open it; **Back** brings you to the chat as you left it.

Local models make mistakes. Open the linked messages to check an answer before you rely on it.

## What stays on your computer

- **Only this computer.** Local Eml refuses a server address that isn't `127.0.0.1`, `::1` or `localhost`, and the connection itself is blocked from going anywhere else. An Ollama on another machine on your network can't be used.
- **Read-only.** The tools can search and read, never change, delete or send anything. Instructions hidden in an email can't make the model do more.
- **Secrets masked.** Passwords, keys and tokens are masked before the model sees them, as for AI agents. The **Mask secrets** switch at the top of **Settings → AI** covers both.
- **Not saved.** The conversation lives in that browser tab. Local Eml doesn't store questions or answers, and its log only records how many tool calls an answer took.
- **Works offline.** [Offline mode](./network#offline-mode) blocks the internet, not your own computer, so Ask keeps working.

## Running Local Eml in WSL

When Local Eml runs inside WSL and Ollama runs on Windows, `127.0.0.1` in WSL is not Windows by default. Either install Ollama inside WSL too, or turn on WSL's mirrored networking (`networkingMode=mirrored` in `.wslconfig`), which makes Windows' `127.0.0.1` reachable from WSL.

## If it doesn't work

- **"Can't reach Ollama at this address."** Start Ollama (`ollama serve`, or the Ollama app), then click the refresh button next to the status.
- **The model answers without searching, or makes things up.** It may not support tool calling, or it may be too small. Try `qwen3:8b` or a larger model.
- **Answers are slow.** Without a GPU, an 8B model can take a minute or more per answer. A smaller model is faster but much less reliable.
