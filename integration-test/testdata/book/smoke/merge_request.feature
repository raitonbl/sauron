Feature: Merge request pipeline

  Scenario: Deploy waits for a manual trigger
    Given the project "group/x"
    And the workflow engine "gitlab-ci"
    And the branch "develop"
    When a merge request is opened into "main"
    Then a workflow should be triggered
    And the jobs should be, within 20m:
      | name      | runs after      | start  | status    |
      | unit-test | lint, sonarqube | AUTO   | SUCCEEDED |
      | deploy    | unit-test       | MANUAL | WAITING   |
    And job "unit-test" log should not match "panic:"
    When a user triggers job "deploy"
    Then job "deploy" status should be SUCCEEDED, within 10m
    And the workflow status should be SUCCEEDED
