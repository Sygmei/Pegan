# Pegan user commands.
#
# Set PEGAN_USER_TOKEN once for the user token returned by the admin module.
# PEGAN_URL can be set to use a different Pegan endpoint.
# PEGAN_TUNNEL_PORT can be set to use a local TCP tunnel while preserving TLS
# for pegan.obencorp.dev, for example 1443 with LightningBNB.

const default_url = "https://pegan.obencorp.dev"

def pegan-url [] {
    $env.PEGAN_URL? | default $default_url
}

def tunnel-port [] {
    $env.PEGAN_TUNNEL_PORT?
}

def tunnel-url [path: string] {
    $"https://pegan.obencorp.dev($path)"
}

def user-token [] {
    let token = $env.PEGAN_USER_TOKEN?
    if ($token | is-empty) {
        error make {msg: "Set PEGAN_USER_TOKEN before using Pegan user commands"}
    }
    $token
}

export def "pegan user copy" [text?: string] {
    let content = if ($text | is-empty) {
        clip paste
    } else {
        $text
    }
    if (tunnel-port | is-not-empty) {
        let port = (tunnel-port)
        let connect_to = $"pegan.obencorp.dev:443:127.0.0.1:" + $port
        let _response = (
            ^curl
            --fail-with-body
            --silent
            --show-error
            --connect-to ($connect_to)
            --header ($"Authorization: Bearer (user-token)")
            --header "Content-Type: text/plain; charset=utf-8"
            --data-binary ($content)
            (tunnel-url "/copy")
        )
    } else {
        let _response = (
            http post
            -t "text/plain; charset=utf-8"
            -H [Authorization $"Bearer (user-token)"]
            ($"(pegan-url)/copy")
            $content
        )
    }
    null
}

export def "pegan user paste" [] {
    if (tunnel-port | is-not-empty) {
        let port = (tunnel-port)
        let connect_to = $"pegan.obencorp.dev:443:127.0.0.1:" + $port
        (
            ^curl
            --fail-with-body
            --silent
            --show-error
            --connect-to ($connect_to)
            --header ($"Authorization: Bearer (user-token)")
            (tunnel-url "/paste")
        )
    } else {
        (
            http get
            -H [Authorization $"Bearer (user-token)"]
            ($"(pegan-url)/paste")
        )
    }
}

export def "pegan user copy-auto" [] {
    pegan user copy (clip paste)
}

export def "pegan user paste-auto" [] {
    pegan user paste | clip copy
}
