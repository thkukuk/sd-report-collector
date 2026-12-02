systemd = dependency('systemd', required: false)
if systemd.found()
  unitdir = systemd.get_variable(pkgconfig: 'systemd_system_unit_dir')
  tmpfilesdir = systemd.get_variable(pkgconfig: 'tmpfiles_dir')
else
  unitdir = get_option('prefix') / 'lib/systemd/system'
  tmpfilesdir = get_option('prefix') / 'lib/tmpfiles.d'
endif

bash_completion = dependency('bash-completion', required: false)
if bash_completion.found()
  bashcompdir = bash_completion.get_variable(pkgconfig: 'completionsdir')
else
  bashcompdir = get_option('datadir') / 'bash-completion/completions'
endif

foreach name : ['sd-report-certs', 'sd-report-collector', 'sd-report-mqtt-client']
  install_data('bash-completion' / name,
    install_dir: bashcompdir,
    install_mode: 'rw-r--r--',
  )
endforeach

install_data('sd-report-collector.conf',
  install_dir: pkgdatadir,
  install_mode: 'rw-r--r--',
)

install_data('describe.v263',
  install_dir: pkgdatadir,
  install_mode: 'rw-r--r--',
)

install_data('favicon.ico',
  install_dir: pkgdatadir,
  install_mode: 'rw-r--r--',
)

install_data('sd-report-collector.service',
  install_dir: unitdir,
  install_mode: 'rw-r--r--',
)

install_data('sd-report-collector-node.service',
  install_dir: unitdir,
  install_mode: 'rw-r--r--',
)

install_data('sd-report-collector-node.timer',
  install_dir: unitdir,
  install_mode: 'rw-r--r--',
)

install_data('tmpfiles.d/sd-report-collector.conf',
  install_dir: tmpfilesdir,
  install_mode: 'rw-r--r--',
)

install_data('tmpfiles.d/sd-report-collector-node.conf',
  install_dir: tmpfilesdir,
  install_mode: 'rw-r--r--',
)

install_emptydir(
  get_option('localstatedir') / 'lib/sd-report-collector',
  install_mode: 'rwxr-xr-x',
)
