Feature: Broken

  Scenario: A line that is not a step
    Given the project "group/x"
    And the workflow engine "gitlab-ci"
    this line is not a step
