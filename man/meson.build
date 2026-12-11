xsltproc_exe = find_program('xsltproc', required : get_option('man'))
want_man = (get_option('man').enabled() or get_option('man').auto()) and xsltproc_exe.found()
xsltproc_flags = [
        '--nonet',
        '--xinclude',
        '--stringparam', 'version', '@0@'.format(meson.project_version()),
        '--stringparam', 'libexecdir', pkglibexecdir,
        '--path',
        '@0@:@1@'.format(meson.current_build_dir(), meson.current_source_dir())]

custom_man_xsl = files('custom-man.xsl')

xslt_cmd = [xsltproc_exe, '-o', '@OUTPUT0@'] + xsltproc_flags

mandir5 = get_option('mandir') / 'man5'
mandir8 = get_option('mandir') / 'man8'

if xsltproc_exe.found()
  custom_target('sd-report-certs.8',
                input : 'sd-report-certs.8.xml',
                output : 'sd-report-certs.8',
                command : xslt_cmd + [custom_man_xsl, '@INPUT@'],
                install : want_man,
                install_dir : mandir8)
  custom_target('sd-report-collector.8',
                input : 'sd-report-collector.8.xml',
                output : ['sd-report-collector.8', 'sd-report-collector.service.8'],
                command : xslt_cmd + [custom_man_xsl, '@INPUT@'],
                install : want_man,
                install_dir : mandir8)
  custom_target('sd-report-collector.conf.5',
                input : 'sd-report-collector.conf.5.xml',
                output : 'sd-report-collector.conf.5',
                command : xslt_cmd + [custom_man_xsl, '@INPUT@'],
                install : want_man,
                install_dir : mandir5)
endif
