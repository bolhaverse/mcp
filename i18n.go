package main

import (
	"net/http"
	"strings"
)

const langCookie = "mcp-lang"

// translations holds every text the pages show, in pt and en. A key missing in one
// language fails TestTextsInBothLanguages.
var translations = map[string]map[string]string{
	"pt": {
		"title":           "mcp",
		"page_title":      "mcp · servidores MCP abertos da bolha",
		"lede":            "MCP é o jeito de dar ferramentas a assistentes como Claude e ChatGPT. Estes servidores são da bolha e abertos a qualquer pessoa: sem conta, sem custo, sem guardar o que passa por eles.",
		"notes":           "Novidades",
		"notes_lede":      "O que mudou em cada versão.",
		"home":            "Início",
		"source":          "código",
		"kicker":          "bolha.io · mcp",
		"hero_a":          "Servidores",
		"hero_b":          "MCP abertos",
		"part_of":         "parte da",
		"part_of_gcn":     "parte do",
		"error_title":     "Algo deu errado",
		"error_404":       "Página não encontrada.",
		"error_500":       "Erro interno. Tente de novo em instantes.",
		"error_other":     "Não foi possível atender o pedido.",
		"servers":         "Servidores",
		"count_one":       "servidor",
		"count_many":      "servidores",
		"up":              "no ar",
		"down":            "fora do ar",
		"unknown":         "verificando",
		"checked_at":      "verificado às",
		"version":         "versão",
		"endpoint":        "Endereço",
		"tools":           "Ferramentas",
		"how":             "Como usar",
		"privacy":         "Privacidade",
		"origin":          "Origem",
		"how_claude_code": "Claude Code, no terminal:",
		"how_claude_ai":   "Claude.ai e Claude Desktop: Configurações → Conectores → Adicionar conector personalizado, e cole o endereço.",
		"how_chatgpt":     "ChatGPT: Configurações → Apps e conectores → Avançado → modo desenvolvedor, e crie um conector com o endereço.",
		"how_other":       "Outros clientes (Cursor, VS Code, Codex...): servidor MCP remoto, transporte HTTP (Streamable HTTP), sem autenticação.",
		"origin_text":     "Servidor de código aberto, rodando na infraestrutura da bolha:",
		"license":         "licença",
		"rules":           "Regras de uso",
		"rule_free":       "Abertos e gratuitos, sem conta nem cadastro.",
		"rule_limit":      "Limite de 60 chamadas por minuto por endereço IP em cada servidor. Acima disso, a resposta é o erro 429 por alguns segundos.",
		"rule_model":      "O modelo que você usa (Claude, ChatGPT...) é de outra empresa: o que você escreve vai para ela, pelas regras dela. Aqui passa só o pedido de ferramenta.",
		"rule_nowarranty": "Serviço da comunidade, sem garantia. A disponibilidade aparece aqui e em",
		"rule_machines":   "A mesma lista, para programas:",
		"legend":          "Legenda",
		"legend_up":       "o servidor respondeu à última verificação, feita de dentro da nossa rede a cada minuto.",
		"legend_down":     "o servidor não respondeu à última verificação. Tente de novo em alguns minutos.",
		"legend_unknown":  "a página acabou de subir e ainda não verificou este servidor.",
	},
	"en": {
		"title":           "mcp",
		"page_title":      "mcp · open MCP servers of the bolha",
		"lede":            "MCP is how assistants such as Claude and ChatGPT get tools. These servers belong to the bolha community and are open to anyone: no account, no cost, nothing kept of what goes through them.",
		"notes":           "Release notes",
		"notes_lede":      "What changed in each version.",
		"home":            "Home",
		"source":          "source code",
		"kicker":          "bolha.io · mcp",
		"hero_a":          "Open",
		"hero_b":          "MCP servers",
		"part_of":         "part of",
		"part_of_gcn":     "part of",
		"error_title":     "Something went wrong",
		"error_404":       "Page not found.",
		"error_500":       "Internal error. Try again in a moment.",
		"error_other":     "The request could not be served.",
		"servers":         "Servers",
		"count_one":       "server",
		"count_many":      "servers",
		"up":              "up",
		"down":            "down",
		"unknown":         "checking",
		"checked_at":      "checked at",
		"version":         "version",
		"endpoint":        "Address",
		"tools":           "Tools",
		"how":             "How to use",
		"privacy":         "Privacy",
		"origin":          "Origin",
		"how_claude_code": "Claude Code, in the terminal:",
		"how_claude_ai":   "Claude.ai and Claude Desktop: Settings → Connectors → Add custom connector, and paste the address.",
		"how_chatgpt":     "ChatGPT: Settings → Apps & Connectors → Advanced → developer mode, and create a connector with the address.",
		"how_other":       "Other clients (Cursor, VS Code, Codex...): remote MCP server, HTTP transport (Streamable HTTP), no authentication.",
		"origin_text":     "Open source server, running on the bolha's infrastructure:",
		"license":         "license",
		"rules":           "Terms of use",
		"rule_free":       "Open and free, no account or sign-up.",
		"rule_limit":      "Up to 60 calls per minute per IP address on each server. Above that, the answer is a 429 error for a few seconds.",
		"rule_model":      "The model you use (Claude, ChatGPT...) belongs to another company: what you write goes to it, under its rules. Only the tool request comes here.",
		"rule_nowarranty": "A community service, without warranty. Availability shows here and on",
		"rule_machines":   "The same list, for programs:",
		"legend":          "Legend",
		"legend_up":       "the server answered the last check, made from inside our network every minute.",
		"legend_down":     "the server did not answer the last check. Try again in a few minutes.",
		"legend_unknown":  "the page has just started and has not checked this server yet.",
	},
}

// language picks pt or en: ?lang= (remembered in a cookie), then the cookie, then
// the browser's Accept-Language, then MCP_LANG.
func (s *server) language(w http.ResponseWriter, r *http.Request) string {
	if l := r.URL.Query().Get("lang"); translations[l] != nil {
		http.SetCookie(w, &http.Cookie{Name: langCookie, Value: l, Path: "/", MaxAge: 365 * 24 * 3600,
			HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode}) // served over HTTPS behind the proxy
		return l
	}
	if c, err := r.Cookie(langCookie); err == nil && translations[c.Value] != nil {
		return c.Value
	}
	for _, part := range strings.Split(r.Header.Get("Accept-Language"), ",") {
		tag := strings.ToLower(strings.TrimSpace(strings.SplitN(part, ";", 2)[0]))
		if base := strings.SplitN(tag, "-", 2)[0]; translations[base] != nil {
			return base
		}
	}
	return s.cfg.lang
}
