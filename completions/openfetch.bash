_openfetch_opts=(
  --once -1 --json --image --video --media --logo --theme --accent --border
  --fps --speed --zen --compact --no-animations --no-animation --no-intro
  --no-particles --no-plugins --no-save --hide --plugins-dir --themes-dir
  --list-themes --list-logos --list-plugins --init-config --once-size --color
  --config --version -v --help -h
)

_openfetch() {
  local cur prev
  COMPREPLY=()
  cur="${COMP_WORDS[COMP_CWORD]}"
  prev="${COMP_WORDS[COMP_CWORD-1]}"
  case "$prev" in
    --image|--video|--media|--logo|--config|--plugins-dir|--themes-dir)
      COMPREPLY=( $(compgen -f -- "$cur") )
      return 0
      ;;
    --theme)
      COMPREPLY=( $(compgen -W "aurora sunset ocean matrix violet mono catppuccin dracula gruvbox nord rose-pine tokyo-night" -- "$cur") )
      return 0
      ;;
    --border)
      COMPREPLY=( $(compgen -W "rounded single double heavy" -- "$cur") )
      return 0
      ;;
    --color)
      COMPREPLY=( $(compgen -W "auto always never" -- "$cur") )
      return 0
      ;;
    --hide)
      COMPREPLY=( $(compgen -W "os kernel uptime packages shell terminal desktop cpu gpu memory swap disk display battery ip locale plugins" -- "$cur") )
      return 0
      ;;
  esac
  if [[ "$cur" == -* ]]; then
    COMPREPLY=( $(compgen -W "${_openfetch_opts[*]}" -- "$cur") )
  else
    COMPREPLY=( $(compgen -f -- "$cur") )
  fi
}
complete -F _openfetch openfetch
