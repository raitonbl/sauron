Feature: Download

  Scenario: A downloaded archive matches its checksum file and holds the release
    When the file "{{ .Parameters.base }}/app.zip" is downloaded as "app"
    Then file "app" should match the checksum file "{{ .Parameters.base }}/SHA256SUMS"
    And archive "app" should contain "bin/app"
    And archive "app" should not contain ".env"
    And archive "app" should contain exactly:
      | entry   |
      | bin/*   |
      | VERSION |
    And archive "app" entry "VERSION" should match "^\d+\.\d+\.\d+\n$"
    When archive "app" entry "VERSION" is saved as "version"
    Then the file "{{ .Parameters.base }}/app.zip" downloaded as "release" should contain:
      | entry   |
      | bin/app |
    And archive "release" entry "VERSION" should contain "{{ .Values.version }}"
